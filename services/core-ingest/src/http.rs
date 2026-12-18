use std::sync::{Arc, Mutex};

use axum::body::Bytes;
use axum::extract::{Path, Query, State};
use axum::http::{HeaderMap, StatusCode};
use axum::response::IntoResponse;
use axum::routing::{get, post};
use axum::{Json, Router};
use serde::Deserialize;
use serde_json::{Value, json};

use crate::directory::{self, PhoneBook};
use crate::idempotency::{self, Claim, MemoryStore};
use crate::ids;
use crate::payments::{self, PaymentSecrets};
use crate::pii;
use crate::publish::{self, AckPolicy, Broker};
use crate::signature;
use crate::trace;

const MAX_BODY: usize = 1_048_576;

#[derive(Clone)]
pub struct AppState {
    pub meta_secret: String,
    pub verify_token: String,
    pub payment_secrets: PaymentSecrets,
    pub region_id: String,
    pub broker: Arc<dyn Broker>,
    pub memory: Arc<Mutex<MemoryStore>>,
    pub valkey_url: Option<String>,
    pub google_wave2: bool,
    pub phones: Arc<dyn PhoneBook>,
}

impl AppState {
    pub fn from_env(broker: Arc<dyn Broker>) -> Self {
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
            broker,
            memory: Arc::new(Mutex::new(MemoryStore::default())),
            valkey_url: std::env::var("VALKEY_URL")
                .ok()
                .filter(|value| !value.is_empty()),
            google_wave2: std::env::var("GOOGLE_WAVE2_EMAIL")
                .ok()
                .is_none_or(|value| value != "false"),
            phones: Arc::from(directory::from_env()),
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
    let lookup = event
        .phone_number_id
        .clone()
        .filter(|phone| !phone.is_empty())
        .unwrap_or_else(|| event.recipient_id.clone());
    if lookup.is_empty() {
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "phone_number_id"}));
    }
    let workspace = match state.phones.workspace_for_phone(&lookup) {
        Ok(Some(workspace)) => workspace,
        Ok(None) => {
            return json_response(StatusCode::NOT_FOUND, json!({"error": "phone_number_id"}));
        }
        Err(_) => {
            return json_response(
                StatusCode::SERVICE_UNAVAILABLE,
                json!({"error": "directory"}),
            );
        }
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
    let claim = match begin_key(state, &full).await {
        Ok(value) => value,
        Err(()) => {
            return json_response(
                StatusCode::SERVICE_UNAVAILABLE,
                json!({"error": "idempotency"}),
            );
        }
    };
    match claim {
        Claim::Duplicate => return json_response(StatusCode::OK, json!({"duplicate": true})),
        Claim::InFlight => {
            return json_response(StatusCode::SERVICE_UNAVAILABLE, json!({"error": "pending"}));
        }
        Claim::Owned => {}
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
        let _ = abort_key(state, &full).await;
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "envelope"}));
    };
    if publish::assert_sprint_contract(&envelope).is_err() {
        let _ = abort_key(state, &full).await;
        return json_response(StatusCode::BAD_REQUEST, json!({"error": "envelope"}));
    }
    let policy = AckPolicy::broker();
    let acked = tokio::time::timeout(policy.timeout, state.broker.publish(&envelope, policy)).await;
    match acked {
        Ok(Ok(())) => {}
        Ok(Err(_)) | Err(_) => {
            let _ = abort_key(state, &full).await;
            return json_response(StatusCode::SERVICE_UNAVAILABLE, json!({"error": "broker"}));
        }
    }
    match promote_key(state, &full).await {
        Ok(true) => json_response(StatusCode::OK, json!({"accepted": true})),
        Ok(false) | Err(()) => json_response(
            StatusCode::SERVICE_UNAVAILABLE,
            json!({"error": "idempotency"}),
        ),
    }
}

async fn begin_key(state: &AppState, full: &str) -> Result<Claim, ()> {
    if let Some(url) = &state.valkey_url {
        return idempotency::begin_valkey(url, full).await.map_err(|_| ());
    }
    let mut store = state.memory.lock().unwrap_or_else(|err| err.into_inner());
    Ok(store.begin(full))
}

async fn promote_key(state: &AppState, full: &str) -> Result<bool, ()> {
    if let Some(url) = &state.valkey_url {
        return idempotency::promote_valkey(url, full).await.map_err(|_| ());
    }
    let mut store = state.memory.lock().unwrap_or_else(|err| err.into_inner());
    Ok(store.promote(full))
}

async fn abort_key(state: &AppState, full: &str) -> Result<bool, ()> {
    if let Some(url) = &state.valkey_url {
        return idempotency::abort_valkey(url, full).await.map_err(|_| ());
    }
    let mut store = state.memory.lock().unwrap_or_else(|err| err.into_inner());
    Ok(store.abort(full))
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
struct GateBroker {
    entered: Mutex<Option<tokio::sync::oneshot::Sender<()>>>,
    release: Mutex<Option<tokio::sync::oneshot::Receiver<()>>>,
}

#[cfg(test)]
impl Broker for GateBroker {
    fn publish<'a>(
        &'a self,
        _envelope: &'a publish::Envelope,
        _policy: publish::AckPolicy,
    ) -> std::pin::Pin<
        Box<dyn std::future::Future<Output = Result<(), publish::BrokerError>> + Send + 'a>,
    > {
        let entered = self
            .entered
            .lock()
            .unwrap_or_else(|err| err.into_inner())
            .take();
        let release = self
            .release
            .lock()
            .unwrap_or_else(|err| err.into_inner())
            .take();
        Box::pin(async move {
            if let Some(sender) = entered {
                let _ = sender.send(());
            }
            if let Some(receiver) = release {
                let _ = receiver.await;
            }
            Ok(())
        })
    }
}

#[cfg(test)]
struct FailBroker;

#[cfg(test)]
impl Broker for FailBroker {
    fn publish<'a>(
        &'a self,
        _envelope: &'a publish::Envelope,
        _policy: publish::AckPolicy,
    ) -> std::pin::Pin<
        Box<dyn std::future::Future<Output = Result<(), publish::BrokerError>> + Send + 'a>,
    > {
        Box::pin(async { Err(publish::BrokerError::Ack) })
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::directory::MapBook;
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
            broker: Arc::new(log),
            memory: Arc::new(Mutex::new(MemoryStore::default())),
            valkey_url: None,
            google_wave2: true,
            phones: Arc::new(demo_book()),
        }
    }

    fn demo_book() -> MapBook {
        let mut book = MapBook::new();
        book.insert("15550001111", WORKSPACE);
        book.insert("recipient", WORKSPACE);
        book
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
        assert_eq!(status, StatusCode::OK);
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
        assert_eq!(status, StatusCode::OK);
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
        assert_eq!(status, StatusCode::OK);
        let records = log.records();
        assert_eq!(records[0].topic, "revenue.signals.detected");
        assert_eq!(records[0].key, WORKSPACE);
    }

    #[tokio::test]
    async fn full_queue_releases_the_idempotency_key() {
        let memory = Arc::new(Mutex::new(MemoryStore::default()));
        let body = whatsapp("wamid.retry");
        let blocked = AppState {
            broker: Arc::new(FailBroker),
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
            broker: Arc::new(log.clone()),
            memory,
            ..state(SharedLog::default())
        };
        let (status, _) = send(open, request()).await;
        assert_eq!(status, StatusCode::OK);
        assert_eq!(log.records().len(), 1);
    }

    #[tokio::test]
    async fn concurrent_duplicate_during_pending_does_not_publish() {
        let (entered_tx, entered_rx) = tokio::sync::oneshot::channel();
        let (release_tx, release_rx) = tokio::sync::oneshot::channel();
        let memory = Arc::new(Mutex::new(MemoryStore::default()));
        let body = whatsapp("wamid.concurrent");
        let gate = AppState {
            broker: Arc::new(GateBroker {
                entered: Mutex::new(Some(entered_tx)),
                release: Mutex::new(Some(release_rx)),
            }),
            memory: memory.clone(),
            ..state(SharedLog::default())
        };
        fn posted(raw: &[u8]) -> Request<Body> {
            Request::builder()
                .method("POST")
                .uri("/webhooks/meta")
                .header("x-hub-signature-256", sign(raw))
                .header("x-workspace-id", WORKSPACE)
                .body(Body::from(raw.to_vec()))
                .unwrap()
        }
        let first_body = body.clone();
        let first = tokio::spawn(async move { send(gate, posted(&first_body)).await });
        entered_rx.await.unwrap();
        let second = AppState {
            broker: Arc::new(SharedLog::default()),
            memory: memory.clone(),
            ..state(SharedLog::default())
        };
        let (status, value) = send(second, posted(&body)).await;
        assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
        assert_eq!(value["error"], "pending");
        release_tx.send(()).unwrap();
        let (status, value) = first.await.unwrap();
        assert_eq!(status, StatusCode::OK);
        assert_eq!(value["accepted"], true);
        let log = SharedLog::default();
        let third = AppState {
            broker: Arc::new(log.clone()),
            memory,
            ..state(SharedLog::default())
        };
        let (status, value) = send(third, posted(&body)).await;
        assert_eq!(status, StatusCode::OK);
        assert_eq!(value["duplicate"], true);
        assert!(log.records().is_empty());
    }

    #[tokio::test]
    async fn unknown_phone_publishes_nothing() {
        let log = SharedLog::default();
        let body = whatsapp("wamid.unknown");
        let mut raw: Value = serde_json::from_slice(&body).unwrap();
        raw["entry"][0]["changes"][0]["value"]["metadata"]["phone_number_id"] =
            json!("19990001111");
        let body = serde_json::to_vec(&raw).unwrap();
        let request = Request::builder()
            .method("POST")
            .uri("/webhooks/meta")
            .header("x-hub-signature-256", sign(&body))
            .header("x-workspace-id", WORKSPACE)
            .body(Body::from(body))
            .unwrap();
        let (status, _) = send(state(log.clone()), request).await;
        assert_eq!(status, StatusCode::NOT_FOUND);
        assert!(log.records().is_empty());
    }

    #[tokio::test]
    async fn workspace_comes_from_the_phone_directory() {
        let log = SharedLog::default();
        let body = whatsapp("wamid.phone");
        let request = Request::builder()
            .method("POST")
            .uri("/webhooks/meta")
            .header("x-hub-signature-256", sign(&body))
            .header("x-workspace-id", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
            .header("traceparent", TRACE)
            .body(Body::from(body))
            .unwrap();
        let (status, _) = send(state(log.clone()), request).await;
        assert_eq!(status, StatusCode::OK);
        assert_eq!(log.records()[0].workspace_id, WORKSPACE);
    }

    #[tokio::test]
    async fn promote_failure_after_ack_does_not_republish() {
        let memory = Arc::new(Mutex::new(MemoryStore::failing_promote()));
        let log = SharedLog::default();
        let body = whatsapp("wamid.promote");
        let posted = || {
            Request::builder()
                .method("POST")
                .uri("/webhooks/meta")
                .header("x-hub-signature-256", sign(&body))
                .header("x-workspace-id", "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb")
                .body(Body::from(body.clone()))
                .unwrap()
        };
        let first = AppState {
            broker: Arc::new(log.clone()),
            memory: memory.clone(),
            ..state(SharedLog::default())
        };
        let (status, value) = send(first, posted()).await;
        assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
        assert_eq!(value["error"], "idempotency");
        assert_eq!(log.records().len(), 1);
        let second_log = SharedLog::default();
        let second = AppState {
            broker: Arc::new(second_log.clone()),
            memory,
            ..state(SharedLog::default())
        };
        let (status, value) = send(second, posted()).await;
        assert_eq!(status, StatusCode::SERVICE_UNAVAILABLE);
        assert_eq!(value["error"], "pending");
        assert!(second_log.records().is_empty());
    }
}
