use std::sync::Arc;

use core_ingest::http::{AppState, router};
use core_ingest::publish::{BoundedQueue, Envelope};

#[tokio::main]
async fn main() -> Result<(), Box<dyn std::error::Error>> {
    let (queue, incoming) = BoundedQueue::pair(1024);
    std::thread::spawn(move || drain(incoming));
    let state = AppState::from_env(Arc::new(queue));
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

fn drain(incoming: std::sync::mpsc::Receiver<Envelope>) {
    while let Ok(envelope) = incoming.recv() {
        eprintln!(
            "kafka record topic={} region={} bytes={}",
            envelope.topic,
            envelope.region_id,
            envelope.payload.len()
        );
    }
}
