#[derive(Clone, Debug, PartialEq, Eq)]
pub struct PublishRequest {
    pub topic: String,
    pub key: String,
    pub region_id: String,
    pub payload: Vec<u8>,
}

#[derive(Clone, Debug, PartialEq, Eq)]
pub struct Envelope {
    pub topic: String,
    pub key: String,
    pub region_id: String,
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
    if request.topic.is_empty() || request.key.is_empty() {
        return Err("record key");
    }
    Ok(Envelope {
        topic: request.topic.clone(),
        key: request.key.clone(),
        region_id: request.region_id.clone(),
        object_prefix: format!("{}/", request.region_id),
        payload: request.payload.clone(),
    })
}

pub trait Publisher {
    fn publish(&mut self, envelope: &Envelope) -> Result<(), &'static str>;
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

    #[test]
    fn envelope_requires_region() {
        let request = PublishRequest {
            topic: "meta.webhooks.raw".to_string(),
            key: "phone".to_string(),
            region_id: "us-east".to_string(),
            payload: b"{}".to_vec(),
        };
        let built = envelope(&request).unwrap();
        assert_eq!(built.object_prefix, "us-east/");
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
}
