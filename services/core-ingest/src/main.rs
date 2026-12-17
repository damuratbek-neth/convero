use std::sync::Arc;

use core_ingest::http::{AppState, router};
use core_ingest::publish::{Broker, LoopbackBroker, UnlinkedKafkaBroker};

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let brokers = std::env::var("KAFKA_BROKERS").unwrap_or_default();
    let http_url = std::env::var("KAFKA_HTTP_URL").unwrap_or_default();
    let broker: Arc<dyn Broker> = if !http_url.is_empty() {
        Arc::new(core_ingest::publish::HttpBroker { base: http_url })
    } else if brokers.is_empty() {
        Arc::new(LoopbackBroker)
    } else {
        Arc::new(UnlinkedKafkaBroker {
            brokers: brokers.split(',').map(str::to_string).collect(),
        })
    };
    let state = AppState::from_env(broker);
    if !matches!(
        state.region_id.as_str(),
        "us-east" | "eu-central" | "me-central"
    ) {
        return Err("REGION_ID".into());
    }
    let listener = tokio::net::TcpListener::bind("0.0.0.0:8081").await?;
    axum::serve(listener, router(state)).await?;
    Ok(())
}
