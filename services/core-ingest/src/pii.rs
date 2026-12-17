use sha2::{Digest, Sha256};

pub const NEVER_HASH: &[&str] = &[
    "ctwa_clid",
    "fbp",
    "fbc",
    "client_ip_address",
    "client_user_agent",
    "ig_sid",
    "page_scoped_user_id",
];

pub fn assert_hashable(field: &str) -> Result<(), &'static str> {
    if NEVER_HASH.contains(&field) {
        Err("field is not hashed")
    } else {
        Ok(())
    }
}

pub fn normalize_phone(raw: &str) -> String {
    raw.chars().filter(|ch| ch.is_ascii_digit()).collect()
}

pub fn normalize_email(raw: &str, google_wave2: bool) -> String {
    let trimmed = raw.trim().to_lowercase();
    if !google_wave2 {
        return trimmed;
    }
    let Some((local, domain)) = trimmed.split_once('@') else {
        return trimmed;
    };
    if domain != "gmail.com" && domain != "googlemail.com" {
        return trimmed;
    }
    let local = local.split('+').next().unwrap_or(local);
    let local: String = local.chars().filter(|ch| *ch != '.').collect();
    format!("{local}@{domain}")
}

pub fn sha256_hex(bytes: &[u8]) -> String {
    let mut hasher = Sha256::new();
    hasher.update(bytes);
    hex::encode(hasher.finalize())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn phone_keeps_digits() {
        assert_eq!(normalize_phone("+1 (415) 555-0100"), "14155550100");
    }

    #[test]
    fn gmail_wave2_strips_dots_and_alias() {
        assert_eq!(
            normalize_email("First.Last+promo@Gmail.com", true),
            "firstlast@gmail.com"
        );
        assert_eq!(
            normalize_email("A.B+c@Example.com", true),
            "a.b+c@example.com"
        );
    }

    #[test]
    fn never_hash_guard() {
        assert!(assert_hashable("ph").is_ok());
        assert!(assert_hashable("fbp").is_err());
        assert!(assert_hashable("ctwa_clid").is_err());
    }

    #[test]
    fn sha256_is_hex() {
        let hashed = sha256_hex(b"14155550100");
        assert_eq!(hashed.len(), 64);
        assert!(hashed.chars().all(|ch| ch.is_ascii_hexdigit()));
    }
}
