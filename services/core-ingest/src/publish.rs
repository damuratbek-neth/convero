use std::future::Future;
use std::pin::Pin;
use std::sync::mpsc::{self, Receiver, SyncSender};
use std::sync::{Arc, Mutex};
use std::time::Duration;

use crate::trace;

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct PublishRequest {
    pub topic: String,
    pub key: String,
    pub region_id: String,
    pub workspace_id: String,
    pub traceparent: String,
    pub payload: Vec<u8>,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Envelope {
    pub topic: String,
    pub key: String,
    pub region_id: String,
    pub workspace_id: String,
    pub traceparent: String,
    pub object_prefix: String,
    pub payload: Vec<u8>,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct RedpandaConfig {
    pub brokers: Vec<String>,
    pub client_id: String,
}

pub fn envelope(request: &PublishRequest) -> Result<Envelope, &'static str> {
    if !matches!(
        request.region_id.as_str(),
        "us-east" | "eu-central" | "me-central"
    ) {
        return Err("region_id");
    }
    if request.topic.is_empty() || request.key.is_empty() || request.workspace_id.is_empty() {
        return Err("record key");
    }
    if request.payload.is_empty() {
        return Err("payload");
    }
    if !trace::is_traceparent(&request.traceparent) {
        return Err("traceparent");
    }
    Ok(Envelope {
        topic: request.topic.clone(),
        key: request.key.clone(),
        region_id: request.region_id.clone(),
        workspace_id: request.workspace_id.clone(),
        traceparent: request.traceparent.clone(),
        object_prefix: format!("{}/", request.region_id),
        payload: request.payload.clone(),
    })
}

pub fn assert_sprint_contract(envelope: &Envelope) -> Result<(), &'static str> {
    match envelope.topic.as_str() {
        "meta.webhooks.raw" | "revenue.signals.detected" => {}
        _ => return Err("topic"),
    }
    if envelope.object_prefix != format!("{}/", envelope.region_id) {
        return Err("prefix");
    }
    if envelope.traceparent.is_empty()
        || envelope.workspace_id.is_empty()
        || envelope.key.is_empty()
    {
        return Err("contract");
    }
    Ok(())
}

pub trait Publisher {
    fn publish(&mut self, envelope: &Envelope) -> Result<(), &'static str>;
}

pub trait Outbound: Send + Sync {
    fn enqueue(&self, envelope: &Envelope) -> Result<(), &'static str>;
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Acks {
    All,
}

#[derive(Clone, Copy, Debug)]
pub struct AckPolicy {
    pub acks: Acks,
    pub timeout: Duration,
}

impl AckPolicy {
    pub const fn broker() -> Self {
        Self {
            acks: Acks::All,
            timeout: Duration::from_secs(2),
        }
    }
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum BrokerError {
    Ack,
    Timeout,
    Backpressure,
}

pub trait Broker: Send + Sync {
    fn publish<'a>(
        &'a self,
        envelope: &'a Envelope,
        policy: AckPolicy,
    ) -> Pin<Box<dyn Future<Output = Result<(), BrokerError>> + Send + 'a>>;
}

pub struct LoopbackBroker;

impl Broker for LoopbackBroker {
    fn publish<'a>(
        &'a self,
        _envelope: &'a Envelope,
        policy: AckPolicy,
    ) -> Pin<Box<dyn Future<Output = Result<(), BrokerError>> + Send + 'a>> {
        Box::pin(async move {
            if policy.acks != Acks::All || policy.timeout.is_zero() {
                return Err(BrokerError::Ack);
            }
            Ok(())
        })
    }
}

pub struct UnlinkedKafkaBroker {
    pub brokers: Vec<String>,
}

impl Broker for UnlinkedKafkaBroker {
    fn publish<'a>(
        &'a self,
        envelope: &'a Envelope,
        policy: AckPolicy,
    ) -> Pin<Box<dyn Future<Output = Result<(), BrokerError>> + Send + 'a>> {
        Box::pin(async move {
            // No Kafka client is linked. A configured broker still fails closed
            // instead of pretending acks=all completed.
            if self.brokers.is_empty() || policy.acks != Acks::All || envelope.key.is_empty() {
                return Err(BrokerError::Ack);
            }
            Err(BrokerError::Ack)
        })
    }
}

#[derive(Debug, Default)]
pub struct RecordingPublisher {
    pub sent: Vec<Envelope>,
}

impl Publisher for RecordingPublisher {
    fn publish(&mut self, envelope: &Envelope) -> Result<(), &'static str> {
        self.sent.push(envelope.clone());
        Ok(())
    }
}

#[derive(Clone, Default)]
pub struct SharedLog {
    sent: Arc<Mutex<Vec<Envelope>>>,
}

impl SharedLog {
    pub fn records(&self) -> Vec<Envelope> {
        self.sent
            .lock()
            .unwrap_or_else(|err| err.into_inner())
            .clone()
    }
}

impl Outbound for SharedLog {
    fn enqueue(&self, envelope: &Envelope) -> Result<(), &'static str> {
        self.sent
            .lock()
            .unwrap_or_else(|err| err.into_inner())
            .push(envelope.clone());
        Ok(())
    }
}

impl Broker for SharedLog {
    fn publish<'a>(
        &'a self,
        envelope: &'a Envelope,
        policy: AckPolicy,
    ) -> Pin<Box<dyn Future<Output = Result<(), BrokerError>> + Send + 'a>> {
        let record = envelope.clone();
        Box::pin(async move {
            if policy.acks != Acks::All {
                return Err(BrokerError::Ack);
            }
            self.sent
                .lock()
                .unwrap_or_else(|err| err.into_inner())
                .push(record);
            Ok(())
        })
    }
}

#[derive(Clone)]
pub struct BoundedQueue {
    tx: SyncSender<Envelope>,
}

impl BoundedQueue {
    pub fn pair(capacity: usize) -> (Self, Receiver<Envelope>) {
        let (tx, rx) = mpsc::sync_channel(capacity);
        (Self { tx }, rx)
    }
}

impl Outbound for BoundedQueue {
    fn enqueue(&self, envelope: &Envelope) -> Result<(), &'static str> {
        self.tx.try_send(envelope.clone()).map_err(|_| "queue full")
    }
}

pub struct RedpandaPublisher {
    pub config: RedpandaConfig,
}

impl Publisher for RedpandaPublisher {
    fn publish(&mut self, envelope: &Envelope) -> Result<(), &'static str> {
        if self.config.brokers.is_empty() || envelope.object_prefix.is_empty() {
            return Err("brokers");
        }
        Err("redpanda client is not linked")
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    fn request() -> PublishRequest {
        PublishRequest {
            topic: "meta.webhooks.raw".to_string(),
            key: "phone".to_string(),
            region_id: "us-east".to_string(),
            workspace_id: "ws".to_string(),
            traceparent: "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01".to_string(),
            payload: b"{}".to_vec(),
        }
    }

    #[test]
    fn envelope_requires_region() {
        let built = envelope(&request()).unwrap();
        assert_eq!(built.object_prefix, "us-east/");
        assert!(assert_sprint_contract(&built).is_ok());
        let mut recorder = RecordingPublisher::default();
        recorder.publish(&built).unwrap();
        assert_eq!(recorder.sent.len(), 1);
        let mut broker = RedpandaPublisher {
            config: RedpandaConfig {
                brokers: vec!["redpanda:9092".to_string()],
                client_id: "core-ingest".to_string(),
            },
        };
        assert!(broker.publish(&built).is_err());
    }

    #[test]
    fn contract_rejects_unknown_topic() {
        let mut built = envelope(&request()).unwrap();
        built.topic = "other.topic".to_string();
        assert!(assert_sprint_contract(&built).is_err());
    }

    #[test]
    fn full_queue_returns_without_a_receiver_wait() {
        let (queue, _rx) = BoundedQueue::pair(1);
        let built = envelope(&request()).unwrap();
        queue.enqueue(&built).unwrap();
        assert!(queue.enqueue(&built).is_err());
    }
}
