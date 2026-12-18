use std::collections::HashMap;

pub const TTL_SECONDS: u64 = 48 * 60 * 60;
pub const PENDING_LEASE_MS: u64 = 30_000;

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
enum Phase {
    Pending,
    Accepted,
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Claim {
    Owned,
    Duplicate,
    InFlight,
}

pub fn key(workspace_id: &str, event_id: &str) -> String {
    format!("idemp:{workspace_id}:{event_id}")
}

#[derive(Debug, Default)]
pub struct MemoryStore {
    phases: HashMap<String, Phase>,
    fail_promote: bool,
}

impl MemoryStore {
    pub fn failing_promote() -> Self {
        Self {
            fail_promote: true,
            ..Self::default()
        }
    }

    pub fn begin(&mut self, key: &str) -> Claim {
        match self.phases.get(key) {
            Some(Phase::Accepted) => Claim::Duplicate,
            Some(Phase::Pending) => Claim::InFlight,
            None => {
                self.phases.insert(key.to_string(), Phase::Pending);
                Claim::Owned
            }
        }
    }

    pub fn promote(&mut self, key: &str) -> bool {
        if self.fail_promote {
            return false;
        }
        if self.phases.get(key) == Some(&Phase::Pending) {
            self.phases.insert(key.to_string(), Phase::Accepted);
            true
        } else {
            false
        }
    }

    pub fn abort(&mut self, key: &str) -> bool {
        if self.phases.get(key) == Some(&Phase::Pending) {
            self.phases.remove(key);
            true
        } else {
            false
        }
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

const PROMOTE_LUA: &str = r#"
if redis.call('GET', KEYS[1]) == 'pending' then
  redis.call('SET', KEYS[1], 'accepted', 'EX', ARGV[1])
  return 1
end
return 0
"#;

const ABORT_LUA: &str = r#"
if redis.call('GET', KEYS[1]) == 'pending' then
  return redis.call('DEL', KEYS[1])
end
return 0
"#;

async fn valkey_conn(url: &str) -> Result<redis::aio::MultiplexedConnection, redis::RedisError> {
    let client = redis::Client::open(url)?;
    client.get_multiplexed_async_connection().await
}

pub async fn begin_valkey(url: &str, key: &str) -> Result<Claim, redis::RedisError> {
    let mut connection = valkey_conn(url).await?;
    let set: Option<String> = redis::cmd("SET")
        .arg(key)
        .arg("pending")
        .arg("NX")
        .arg("PX")
        .arg(PENDING_LEASE_MS)
        .query_async(&mut connection)
        .await?;
    if set.is_some() {
        return Ok(Claim::Owned);
    }
    let current: Option<String> = redis::cmd("GET")
        .arg(key)
        .query_async(&mut connection)
        .await?;
    Ok(match current.as_deref() {
        Some("accepted") => Claim::Duplicate,
        _ => Claim::InFlight,
    })
}

pub async fn promote_valkey(url: &str, key: &str) -> Result<bool, redis::RedisError> {
    let mut connection = valkey_conn(url).await?;
    let updated: i64 = redis::cmd("EVAL")
        .arg(PROMOTE_LUA)
        .arg(1)
        .arg(key)
        .arg(TTL_SECONDS)
        .query_async(&mut connection)
        .await?;
    Ok(updated == 1)
}

pub async fn abort_valkey(url: &str, key: &str) -> Result<bool, redis::RedisError> {
    let mut connection = valkey_conn(url).await?;
    let deleted: i64 = redis::cmd("EVAL")
        .arg(ABORT_LUA)
        .arg(1)
        .arg(key)
        .query_async(&mut connection)
        .await?;
    Ok(deleted == 1)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn two_phase_lease_promotes_only_after_ack() {
        let mut store = MemoryStore::default();
        let key = key("ws", "evt");
        assert_eq!(store.begin(&key), Claim::Owned);
        assert_eq!(store.begin(&key), Claim::InFlight);
        assert!(store.abort(&key));
        assert_eq!(store.begin(&key), Claim::Owned);
        assert!(store.promote(&key));
        assert_eq!(store.begin(&key), Claim::Duplicate);
        assert!(!store.abort(&key));
        assert_eq!(TTL_SECONDS, 172_800);
        assert_eq!(PENDING_LEASE_MS, 30_000);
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
