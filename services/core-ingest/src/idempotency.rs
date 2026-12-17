use std::collections::HashSet;

pub const TTL_SECONDS: u64 = 48 * 60 * 60;

pub fn key(workspace_id: &str, event_id: &str) -> String {
    format!("idemp:{workspace_id}:{event_id}")
}

pub trait IdempotencyStore {
    fn reserve(&mut self, key: &str) -> bool;
    fn release(&mut self, key: &str);
}

#[derive(Debug, Default)]
pub struct MemoryStore {
    keys: HashSet<String>,
}

impl IdempotencyStore for MemoryStore {
    fn reserve(&mut self, key: &str) -> bool {
        self.keys.insert(key.to_string())
    }

    fn release(&mut self, key: &str) {
        self.keys.remove(key);
    }
}

pub fn ig_echo_fingerprint(sender: &str, recipient: &str, timestamp: &str, body: &str) -> String {
    use sha2::{Digest, Sha256};
    let mut hasher = Sha256::new();
    hasher.update(sender.as_bytes());
    hasher.update(b"|");
    hasher.update(recipient.as_bytes());
    hasher.update(b"|");
    hasher.update(timestamp.as_bytes());
    hasher.update(b"|");
    hasher.update(body.as_bytes());
    hex::encode(hasher.finalize())
}

pub async fn reserve_valkey(url: &str, key: &str) -> Result<bool, redis::RedisError> {
    let client = redis::Client::open(url)?;
    let mut connection = client.get_multiplexed_async_connection().await?;
    let set: Option<String> = redis::cmd("SET")
        .arg(key)
        .arg("1")
        .arg("NX")
        .arg("EX")
        .arg(TTL_SECONDS)
        .query_async(&mut connection)
        .await?;
    Ok(set.is_some())
}

pub async fn release_valkey(url: &str, key: &str) -> Result<(), redis::RedisError> {
    let client = redis::Client::open(url)?;
    let mut connection = client.get_multiplexed_async_connection().await?;
    let _: i64 = redis::cmd("DEL")
        .arg(key)
        .query_async(&mut connection)
        .await?;
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reserve_is_once_per_key() {
        let mut store = MemoryStore::default();
        let key = key("ws", "evt");
        assert!(store.reserve(&key));
        assert!(!store.reserve(&key));
        store.release(&key);
        assert!(store.reserve(&key));
        assert_eq!(TTL_SECONDS, 172_800);
    }

    #[test]
    fn ig_echo_fingerprint_is_stable() {
        let first = ig_echo_fingerprint("sender", "recipient", "1700000000", "hello");
        let second = ig_echo_fingerprint("sender", "recipient", "1700000000", "hello");
        let changed = ig_echo_fingerprint("sender", "recipient", "1700000000", "other");
        assert_eq!(first, second);
        assert_ne!(first, changed);
        assert_eq!(first.len(), 64);
    }
}
