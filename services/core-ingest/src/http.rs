use std::sync::{Arc, Mutex};

use axum::body::Bytes;
use axum::extract::{Path, Query, State};
use axum::http::{HeaderMap, StatusCode};
use axum::response::IntoResponse;
use axum::routing::{get, post};
use axum::{Json, Router};
use serde::Deserialize;
use serde_json::{Value, json};

use crate::idempotency::{self, IdempotencyStore, MemoryStore};
use crate::ids;
use crate::payments::{self, PaymentSecrets};
use crate::pii;
use crate::publish::{self, Outbound};
use crate::signature;
use crate::trace;

const MAX_BODY: usize = 1_048_576;

#[derive(Clone)]
pub struct AppState {
    pub meta_secret: String,
    pub verify_token: String,
    pub payment_secrets: PaymentSecrets,
    pub region_id: String,
    pub outbound: Arc<dyn Outbound>,
    pub memory: Arc<Mutex<MemoryStore>>,
    pub valkey_url: Option<String>,
    pub google_wave2: bool,
}

impl AppState {
    pub fn from_env(outbound: Arc<dyn Outbound>) -> Self {
        let region_id = env_string("REGION_ID");
        Self {
            meta_secret: env_string("META_APP_SECRET"),
            verify_token: env_string("META_VERIFY_TOKEN"),
            payment_secrets: PaymentSecrets::from_env(),
            region_id: if region_id.is_empty() {
                "us-east".to_string()
            } else {
                region_id
            },
            outbound,
            memory: Arc::new(Mutex::new(MemoryStore::default())),
            valkey_url: std::env::var("VALKEY_URL")
                .ok()
                .filter(|value| !value.is_empty()),
            google_wave2: std::env::var("GOOGLE_WAVE2_EMAIL")
                .ok()
                .is_none_or(|value| value != "false"),
        }
    }
}

pub fn router(state: AppState) -> Router {
    Router::new()
        .route("/health", get(health))
        .route("/webhooks/meta", get(meta_challenge).post(meta_post))
        .route("/webhooks/payments/{provider}", post(payment_post))
        .route("/webhooks/paddle", post(paddle_post))
        .with_state(state)
}

async fn health() -> Json<Value> {
    Json(json!({"status": "ok", "service": "core-ingest"}))
}

#[derive(Deserialize)]
struct HubQuery {
    #[serde(rename = "hub.mode")]
    mode: String,
    #[serde(rename = "hub.verify_token")]
    verify_token: String,
    #[serde(rename = "hub.challenge")]
    challenge: String,
}

async fn meta_challenge(State(state): State<AppState>, Query(query): Query<HubQuery>) -> Response {
    if state.verify_token.is_empty() {
        return json_response(StatusCode::SERVICE_UNAVAILABLE, json!({"error": "secret"}));
    }
    let mode_ok = query.mode == "subscribe";
    let token_ok =
        signature::constant_time_eq(query.verify_token.as_bytes(), state.verify_token.as_bytes());
    if !mode_ok | !token_ok {
        return json_response(StatusCode::FORBIDDEN, json!({"error": "challenge"}));
    }
    if query.challenge.len() > 256 || query.challenge.chars().any(char::is_control) {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "challenge"}));
    }
    (StatusCode::OK, query.challenge).into_response()
}

async fn meta_post(State(state): State<AppState>, headers: HeaderMap, body: Bytes) -> Response {
    if state.meta_secret.is_empty() {
        return json_response(StatusCode::SERVICE_UNAVAILABLE, json!({"error": "secret"}));
    }
    if let Some(response) = reject_body(&body) {
        return response;
    }
    let Some(header) = headers
        .get("x-hub-signature-256")
        .and_then(|value| value.to_str().ok())
    else {
        return json_response(StatusCode::UNAUTHORIZED, json!({"error": "signature"}));
    };
    if !signature::verify_meta_signature(state.meta_secret.as_bytes(), &body, header) {
        return json_response(StatusCode::UNAUTHORIZED, json!({"error": "signature"}));
    }
    let Ok(payload) = serde_json::from_slice::<Value>(&body) else {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "json"}));
    };
    let Some(workspace) = workspace_of(&headers) else {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "workspace"}));
    };
    let event = ids::parse_messaging(&payload);
    if !event.instagram
        && !event.sender_id.is_empty()
        && pii::hash_contact(&event.sender_id, "", state.google_wave2).is_err()
    {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "pii"}));
    }
    let Ok(identity) = ids::event_identity(&event) else {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "message id"}));
    };
    let Ok(record_key) = ids::record_key(&event) else {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "phone_number_id"}));
    };
    accept(
        &state,
        "meta.webhooks.raw",
        record_key,
        workspace,
        identity,
        body.to_vec(),
        trace::resolve(
            headers
                .get("traceparent")
                .and_then(|value| value.to_str().ok()),
        ),
    )
    .await
}

async fn payment_post(
    State(state): State<AppState>,
    Path(provider): Path<String>,
    headers: HeaderMap,
    body: Bytes,
) -> Response {
    let Some(canonical) = canonical_provider(&provider) else {
        return json_response(StatusCode::NOT_FOUND, json!({"error": "provider"}));
    };
    let Some(secret) = state.payment_secrets.get(canonical) else {
        return json_response(StatusCode::SERVICE_UNAVAILABLE, json!({"error": "secret"}));
    };
    if let Some(response) = reject_body(&body) {
        return response;
    }
    match payments::verify(canonical, secret.as_bytes(), &headers, &body) {
        Ok(true) => {}
        Ok(false) => {
            return json_response(StatusCode::UNAUTHORIZED, json!({"error": "signature"}));
        }
        Err(_) => return json_response(StatusCode::NOT_FOUND, json!({"error": "provider"})),
    }
    let Some(workspace) = workspace_of(&headers) else {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "workspace"}));
    };
    accept(
        &state,
        "revenue.signals.detected",
        workspace.clone(),
        workspace,
        payments::payment_identity(canonical, &body),
        body.to_vec(),
        trace::resolve(
            headers
                .get("traceparent")
                .and_then(|value| value.to_str().ok()),
        ),
    )
    .await
}

async fn paddle_post(State(state): State<AppState>, headers: HeaderMap, body: Bytes) -> Response {
    if state.payment_secrets.paddle.is_empty() {
        return json_response(StatusCode::SERVICE_UNAVAILABLE, json!({"error": "secret"}));
    }
    if let Some(response) = reject_body(&body) {
        return response;
    }
    let header = headers
        .get("paddle-signature")
        .and_then(|value| value.to_str().ok());
    if !payments::verify_paddle(state.payment_secrets.paddle.as_bytes(), header, &body) {
        return json_response(StatusCode::UNAUTHORIZED, json!({"error": "signature"}));
    }
    let Some(workspace) = workspace_of(&headers) else {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "workspace"}));
    };
    accept(
        &state,
        "revenue.signals.detected",
        workspace.clone(),
        workspace,
        payments::payment_identity("paddle", &body),
        body.to_vec(),
        trace::resolve(
            headers
                .get("traceparent")
                .and_then(|value| value.to_str().ok()),
        ),
    )
    .await
}

async fn accept(
    state: &AppState,
    topic: &str,
    key: String,
    workspace_id: String,
    identity: String,
    payload: Vec<u8>,
    traceparent: String,
) -> Response {
    let full = idempotency::key(&workspace_id, &identity);
    let reserved = match reserve_key(state, &full).await {
        Ok(value) => value,
        Err(()) => {
            return json_response(
                StatusCode::SERVICE_UNAVAILABLE,
                json!({"error": "idempotency"}),
            );
        }
    };
    if !reserved {
        return json_response(StatusCode::OK, json!({"duplicate": true}));
    }
    let built = publish::envelope(&publish::PublishRequest {
        topic: topic.to_string(),
        key,
        region_id: state.region_id.clone(),
        workspace_id,
        traceparent,
        payload,
    });
    let Ok(envelope) = built else {
        release_key(state, &full).await;
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "envelope"}));
    };
    if publish::assert_sprint_contract(&envelope).is_err()
        || state.outbound.enqueue(&envelope).is_err()
    {
        release_key(state, &full).await;
        return json_response(StatusCode::SERVICE_UNAVAILABLE, json!({"error": "queue"}));
    }
    json_response(StatusCode::ACCEPTED, json!({"accepted": true}))
}

async fn reserve_key(state: &AppState, full: &str) -> Result<bool, ()> {
    if let Some(url) = &state.valkey_url {
        return idempotency::reserve_valkey(url, full).await.map_err(|_| ());
    }
    let mut store = state.memory.lock().unwrap_or_else(|err| err.into_inner());
    Ok(store.reserve(full))
}

async fn release_key(state: &AppState, full: &str) {
    if let Some(url) = &state.valkey_url {
        let _ = idempotency::release_valkey(url, full).await;
        return;
    }
    let mut store = state.memory.lock().unwrap_or_else(|err| err.into_inner());
    store.release(full);
}

fn reject_body(body: &Bytes) -> Option<Response> {
    if body.len() > MAX_BODY {
        return Some(json_response(
            StatusCode::PAYLOAD_TOO_LARGE,
            json!({"error": "body"}),
        ));
    }
    if body.is_empty() {
        return Some(json_response(
            StatusCode::BAD_REQUEST,
            json!({"error": "body"}),
        ));
    }
    None
}

fn workspace_of(headers: &HeaderMap) -> Option<String> {
    let value = headers.get("x-workspace-id")?.to_str().ok()?;
    if value.is_empty()
        || value.len() > 128
        || !value
            .bytes()
            .all(|byte| byte.is_ascii_alphanumeric() || byte == b'-' || byte == b'_')
    {
        return None;
    }
    Some(value.to_string())
}

fn canonical_provider(provider: &str) -> Option<&'static str> {
    match provider {
        "stripe" => Some("stripe"),
        "shopify" => Some("shopify"),
        "mercadopago" | "mercado-pago" => Some("mercadopago"),
        "tap" => Some("tap"),
        "xendit" => Some("xendit"),
        _ => None,
    }
}

fn env_string(name: &str) -> String {
    std::env::var(name).unwrap_or_default()
}

fn json_response(status: StatusCode, body: Value) -> Response {
    (status, Json(body)).into_response()
}

type Response = axum::response::Response;

#[cfg(test)]
struct FullQueue;

#[cfg(test)]
impl Outbound for FullQueue {
    fn enqueue(&self, _envelope: &publish::Envelope) -> Result<(), &'static str> {
        Err("queue full")
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::publish::SharedLog;
    use axum::body::Body;
    use axum::http::Request;
    use hmac::{Hmac, KeyInit, Mac};
    use http_body_util::BodyExt;
    use sha2::Sha256;
    use tower::ServiceExt;

    const SECRET: &str = "test-secret";
    const WORKSPACE: &str = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa";
    const TRACE: &str = "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01";

    fn state(log: SharedLog) -> AppState {
        AppState {
            meta_secret: SECRET.to_string(),
            verify_token: "verify-token".to_string(),
            payment_secrets: PaymentSecrets {
                stripe: SECRET.to_string(),
                shopify: SECRET.to_string(),
                mercadopago: SECRET.to_string(),
                tap: SECRET.to_string(),
                xendit: SECRET.to_string(),
                paddle: SECRET.to_string(),
            },
            region_id: "us-east".to_string(),
            outbound: Arc::new(log),
            memory: Arc::new(Mutex::new(MemoryStore::default())),
            valkey_url: None,
            google_wave2: true,
        }
    }

    fn sign(body: &[u8]) -> String {
        let mut mac = Hmac::<Sha256>::new_from_slice(SECRET.as_bytes()).unwrap();
        mac.update(body);
        format!("sha256={}", hex::encode(mac.finalize().into_bytes()))
    }

    fn whatsapp(id: &str) -> Vec<u8> {
        serde_json::to_vec(&json!({
            "object": "whatsapp_business_account",
            "entry": [{
                "changes": [{
                    "value": {
                        "metadata": {"phone_number_id": "15550001111"},
                        "messages": [{
                            "id": id,
                            "from": "14155550100",
                            "timestamp": "1700000000",
                            "text": {"body": "hi"}
                        }]
                    }
                }]
            }]
        }))
        .unwrap()
    }

    async fn send(app_state: AppState, request: Request<Body>) -> (StatusCode, Value) {
        let response = router(app_state).oneshot(request).await.unwrap();
        let status = response.status();
        let bytes = response.into_body().collect().await.unwrap().to_bytes();
        let value = serde_json::from_slice(&bytes)
            .unwrap_or(Value::String(String::from_utf8_lossy(&bytes).into_owned()));
        (status, value)
    }

    #[tokio::test]
    async fn missing_and_bad_signatures_are_rejected() {
        let log = SharedLog::default();
        let body = whatsapp("wamid.1");
        let missing = Request::builder()
            .method("POST")
            .uri("/webhooks/meta")
            .body(Body::from(body.clone()))
            .unwrap();
        let (status, _) = send(state(log.clone()), missing).await;
        assert_eq!(status, StatusCode::UNAUTHORIZED);
        let bad = Request::builder()
            .method("POST")
            .uri("/webhooks/meta")
            .header(
                "x-hub-signature-256",
                "sha256=aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa",
            )
            .body(Body::from(body))
            .unwrap();
        let (status, _) = send(state(log.clone()), bad).await;
        assert_eq!(status, StatusCode::UNAUTHORIZED);
        assert!(log.records().is_empty());
    }

    #[tokio::test]
    async fn duplicate_wamid_publishes_once() {
        let log = SharedLog::default();
        let app = state(log.clone());
        let body = whatsapp("wamid.HBgL");
        let request = || {
            Request::builder()
                .method("POST")
                .uri("/webhooks/meta")
                .header("x-hub-signature-256", sign(&body))
                .header("x-workspace-id", WORKSPACE)
                .header("traceparent", TRACE)
                .body(Body::from(body.clone()))
                .unwrap()
        };
        let (status, value) = send(app.clone(), request()).await;
        assert_eq!(status, StatusCode::ACCEPTED);
        assert_eq!(value["accepted"], true);
        let (status, value) = send(app, request()).await;
        assert_eq!(status, StatusCode::OK);
        assert_eq!(value["duplicate"], true);
        let records = log.records();
        assert_eq!(records.len(), 1);
        assert_eq!(records[0].topic, "meta.webhooks.raw");
        assert_eq!(records[0].key, "15550001111");
        assert_eq!(records[0].region_id, "us-east");
        assert_eq!(records[0].object_prefix, "us-east/");
        assert_eq!(records[0].workspace_id, WORKSPACE);
        assert_eq!(records[0].traceparent, TRACE);
        assert_eq!(records[0].payload, body);
        assert!(publish::assert_sprint_contract(&records[0]).is_ok());
    }

    #[tokio::test]
    async fn ig_echo_without_message_id_uses_a_stable_fingerprint() {
        let log = SharedLog::default();
        let app = state(log.clone());
        let body = br#"{"object":"instagram","entry":[{"id":"ig-1","messaging":[{"sender":{"id":"sender"},"recipient":{"id":"recipient"},"timestamp":1700000000,"message":{"is_echo":true,"text":"hello"}}]}]}"#.to_vec();
        let request = || {
            Request::builder()
                .method("POST")
                .uri("/webhooks/meta")
                .header("x-hub-signature-256", sign(&body))
                .header("x-workspace-id", WORKSPACE)
                .body(Body::from(body.clone()))
                .unwrap()
        };
        let (status, _) = send(app.clone(), request()).await;
        assert_eq!(status, StatusCode::ACCEPTED);
        let (status, value) = send(app, request()).await;
        assert_eq!(status, StatusCode::OK);
        assert_eq!(value["duplicate"], true);
        let records = log.records();
        assert_eq!(records.len(), 1);
        assert_eq!(records[0].key, "recipient");
        assert!(records[0].traceparent.starts_with("00-"));
    }

    #[tokio::test]
    async fn challenge_and_stripe_revenue_record() {
        let log = SharedLog::default();
        let app = state(log.clone());
        let challenge = Request::builder()
            .uri("/webhooks/meta?hub.mode=subscribe&hub.verify_token=verify-token&hub.challenge=12345")
            .body(Body::empty())
            .unwrap();
        let response = router(app.clone()).oneshot(challenge).await.unwrap();
        assert_eq!(response.status(), StatusCode::OK);
        let bytes = response.into_body().collect().await.unwrap().to_bytes();
        assert_eq!(&bytes[..], b"12345");

        let body = br#"{"id":"evt_1"}"#;
        let signed = format!("1700000000.{}", std::str::from_utf8(body).unwrap());
        let mut mac = Hmac::<Sha256>::new_from_slice(SECRET.as_bytes()).unwrap();
        mac.update(signed.as_bytes());
        let digest = hex::encode(mac.finalize().into_bytes());
        let request = Request::builder()
            .method("POST")
            .uri("/webhooks/payments/stripe")
            .header("stripe-signature", format!("t=1700000000,v1={digest}"))
            .header("x-workspace-id", WORKSPACE)
            .header("traceparent", TRACE)
            .body(Body::from(body.to_vec()))
            .unwrap();
        let (status, _) = send(app, request).await;
        assert_eq!(status, StatusCode::ACCEPTED);
        let records = log.records();
        assert_eq!(records[0].topic, "revenue.signals.detected");
        assert_eq!(records[0].key, WORKSPACE);
    }

    #[tokio::test]
    async fn full_queue_releases_the_idempotency_key() {
        let memory = Arc::new(Mutex::new(MemoryStore::default()));
        let body = whatsapp("wamid.retry");
        let blocked = AppState {
            outbound: Arc::new(FullQueue),
            memory: memory.clone(),
            ..state(SharedLog::default())
        };
        let request = || {
            Request::builder()
                .method("POST")
                .uri("/webhooks/meta")
                .header("x-hub-signature-256", sign(&body))
                .header("x-workspace-id", WORKSPACE)
                .body(Body::from(body.clone()))
                .unwrap()
        };
        let (status, _) = send(blocked, request()).await;
        assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
        let log = SharedLog::default();
        let open = AppState {
            outbound: Arc::new(log.clone()),
            memory,
            ..state(SharedLog::default())
        };
        let (status, _) = send(open, request()).await;
        assert_eq!(status, StatusCode::ACCEPTED);
        assert_eq!(log.records().len(), 1);
    }
}
