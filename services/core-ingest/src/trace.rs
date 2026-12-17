use std::sync::atomic::{AtomicU64, Ordering};
use std::time::{SystemTime, UNIX_EPOCH};

static COUNTER: AtomicU64 = AtomicU64::new(1);

pub fn is_traceparent(value: &str) -> bool {
    let mut parts = value.split('-');
    let Some(version) = parts.next() else {
        return false;
    };
    let Some(trace_id) = parts.next() else {
        return false;
    };
    let Some(span_id) = parts.next() else {
        return false;
    };
    let Some(flags) = parts.next() else {
        return false;
    };
    if parts.next().is_some() {
        return false;
    }
    version == "00"
        && hex_len(trace_id, 32)
        && hex_len(span_id, 16)
        && hex_len(flags, 2)
        && trace_id != "00000000000000000000000000000000"
        && span_id != "0000000000000000"
}

pub fn resolve(incoming: Option<&str>) -> String {
    if let Some(value) = incoming
        && is_traceparent(value)
    {
        return value.to_string();
    }
    new_traceparent()
}

pub fn new_traceparent() -> String {
    let ticks = SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map(|duration| duration.as_nanos())
        .unwrap_or(1);
    let span = COUNTER.fetch_add(1, Ordering::Relaxed);
    format!("00-{ticks:032x}-{span:016x}-01")
}

fn hex_len(value: &str, len: usize) -> bool {
    value.len() == len && value.chars().all(|ch| ch.is_ascii_hexdigit())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn resolve_keeps_a_valid_header() {
        let header = "00-0123456789abcdef0123456789abcdef-0123456789abcdef-01";
        assert_eq!(resolve(Some(header)), header);
        assert!(is_traceparent(&resolve(None)));
        assert!(!is_traceparent(
            "00-00000000000000000000000000000000-0123456789abcdef-01"
        ));
    }
}
