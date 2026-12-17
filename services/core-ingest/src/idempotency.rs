use std::collections::HashSet;

pub const TTL_SECONDS: u64 = 48 * 60 * 60;

pub fn key(workspace_id: &str, event_id: &str) -> String {
    format!("idemp:{workspace_id}:{event_id}")
}

pub trait IdempotencyStore {
    fn reserve(&mut self, key: &str) -> bool;
}

#[derive(Debug, Default)]
pub struct MemoryStore {
    keys: HashSet<String>,
}

impl IdempotencyStore for MemoryStore {
    fn reserve(&mut self, key: &str) -> bool {
        self.keys.insert(key.to_string())
    }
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

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn reserve_is_once_per_key() {
        let mut store = MemoryStore::default();
        let key = key("ws", "evt");
        assert!(store.reserve(&key));
        assert!(!store.reserve(&key));
        assert_eq!(TTL_SECONDS, 172_800);
    }
}
