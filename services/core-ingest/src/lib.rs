//! Ingest webhooks. Verify the raw body, reserve a 48h key, then enqueue a Kafka record.

pub mod directory;
pub mod http;
pub mod idempotency;
pub mod ids;
pub mod payments;
pub mod phash;
pub mod pii;
pub mod publish;
pub mod signature;
pub mod trace;

pub const IDEMPOTENCY_TTL_SECONDS: u64 = idempotency::TTL_SECONDS;

#[derive(Debug, PartialEq, Eq)]
pub struct Prepared {
    pub idempotency_key: String,
    pub phone_sha256: String,
    pub email_sha256: String,
    pub perceptual_hash: u64,
    pub envelope: publish::Envelope,
}

pub struct PrepareInput<'a> {
    pub workspace_id: &'a str,
    pub event_id: &'a str,
    pub region_id: &'a str,
    pub topic: &'a str,
    pub record_key: &'a str,
    pub phone: &'a str,
    pub email: &'a str,
    pub google_wave2: bool,
    pub samples: &'a [u8; 64],
    pub payload: &'a [u8],
    pub traceparent: &'a str,
}

pub fn prepare(input: &PrepareInput<'_>) -> Result<Prepared, &'static str> {
    let phone_norm = pii::normalize_phone(input.phone);
    let email_norm = pii::normalize_email(input.email, input.google_wave2);
    pii::assert_hashable("ph")?;
    pii::assert_hashable("em")?;
    let envelope = publish::envelope(&publish::PublishRequest {
        topic: input.topic.to_string(),
        key: input.record_key.to_string(),
        region_id: input.region_id.to_string(),
        workspace_id: input.workspace_id.to_string(),
        traceparent: input.traceparent.to_string(),
        payload: input.payload.to_vec(),
    })?;
    Ok(Prepared {
        idempotency_key: idempotency::key(input.workspace_id, input.event_id),
        phone_sha256: pii::sha256_hex(phone_norm.as_bytes()),
        email_sha256: pii::sha256_hex(email_norm.as_bytes()),
        perceptual_hash: phash::average_hash(input.samples),
        envelope,
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn config_ttl_matches_constant() {
        let text = include_str!("../config/ingest.toml");
        assert!(text.contains("idempotency_ttl_seconds = 172800"));
        assert_eq!(IDEMPOTENCY_TTL_SECONDS, 172_800);
    }

    #[test]
    fn prepare_hashes_and_prefixes_region() {
        let samples = [8u8; 64];
        let prepared = prepare(&PrepareInput {
            workspace_id: "ws",
            event_id: "evt",
            region_id: "eu-central",
            topic: "meta.webhooks.raw",
            record_key: "15550001111",
            phone: "+1 555 000 1111",
            email: "A.B+tag@gmail.com",
            google_wave2: true,
            samples: &samples,
            payload: b"{}",
            traceparent: "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01",
        })
        .unwrap();
        assert_eq!(prepared.idempotency_key, "idemp:ws:evt");
        assert_eq!(prepared.envelope.object_prefix, "eu-central/");
        assert_eq!(prepared.email_sha256.len(), 64);
    }
}
