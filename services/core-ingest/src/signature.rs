use hmac::{Hmac, KeyInit, Mac};
use sha2::Sha256;

type HmacSha256 = Hmac<Sha256>;

pub fn verify_hmac_sha256(secret: &[u8], message: &[u8], mac: &[u8]) -> bool {
    let Ok(mut hasher) = HmacSha256::new_from_slice(secret) else {
        return false;
    };
    hasher.update(message);
    hasher.verify_slice(mac).is_ok()
}

/// Compares every byte. A length mismatch still walks the longer input.
pub fn constant_time_eq(left: &[u8], right: &[u8]) -> bool {
    let len = left.len().max(right.len());
    if len == 0 {
        return true;
    }
    let mut diff = u8::from(left.len() != right.len());
    for index in 0..len {
        let a = left.get(index).copied().unwrap_or(0);
        let b = right.get(index).copied().unwrap_or(0);
        diff |= a ^ b;
    }
    diff == 0
}

pub fn verify_meta_signature(secret: &[u8], body: &[u8], header: &str) -> bool {
    let Some(encoded) = header.strip_prefix("sha256=") else {
        return false;
    };
    let Ok(provided) = hex::decode(encoded) else {
        return false;
    };
    verify_hmac_sha256(secret, body, &provided)
}

pub fn verify_signed_request(secret: &[u8], signed_request: &str) -> bool {
    let Some((encoded_sig, payload)) = signed_request.split_once('.') else {
        return false;
    };
    let Ok(sig) = base64url_decode(encoded_sig) else {
        return false;
    };
    verify_hmac_sha256(secret, payload.as_bytes(), &sig)
}

fn base64url_decode(input: &str) -> Result<Vec<u8>, ()> {
    fn value(byte: u8) -> Result<u8, ()> {
        match byte {
            b'A'..=b'Z' => Ok(byte - b'A'),
            b'a'..=b'z' => Ok(byte - b'a' + 26),
            b'0'..=b'9' => Ok(byte - b'0' + 52),
            b'-' => Ok(62),
            b'_' => Ok(63),
            _ => Err(()),
        }
    }
    let mut bytes = Vec::new();
    let filtered: Vec<u8> = input.bytes().filter(|byte| *byte != b'=').collect();
    let mut index = 0;
    while index + 4 <= filtered.len() {
        let a = value(filtered[index])?;
        let b = value(filtered[index + 1])?;
        let c = value(filtered[index + 2])?;
        let d = value(filtered[index + 3])?;
        bytes.push((a << 2) | (b >> 4));
        bytes.push((b << 4) | (c >> 2));
        bytes.push((c << 6) | d);
        index += 4;
    }
    let rest = filtered.len() - index;
    if rest == 2 {
        let a = value(filtered[index])?;
        let b = value(filtered[index + 1])?;
        bytes.push((a << 2) | (b >> 4));
    } else if rest == 3 {
        let a = value(filtered[index])?;
        let b = value(filtered[index + 1])?;
        let c = value(filtered[index + 2])?;
        bytes.push((a << 2) | (b >> 4));
        bytes.push((b << 4) | (c >> 2));
    } else if rest != 0 {
        return Err(());
    }
    Ok(bytes)
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn meta_header_round_trip() {
        let secret = b"app-secret";
        let body = br#"{"object":"whatsapp_business_account"}"#;
        let mut mac = HmacSha256::new_from_slice(secret).unwrap();
        mac.update(body);
        let header = format!("sha256={}", hex::encode(mac.finalize().into_bytes()));
        assert!(verify_meta_signature(secret, body, &header));
        assert!(!verify_meta_signature(secret, body, "sha256=abcd"));
        assert!(!verify_meta_signature(secret, body, "sha1=00"));
    }

    #[test]
    fn signed_request_round_trip() {
        let secret = b"app-secret";
        let payload = "eyJ1c2VyX2lkIjoiMSJ9";
        let mut mac = HmacSha256::new_from_slice(secret).unwrap();
        mac.update(payload.as_bytes());
        let sig = base64url_encode(&mac.finalize().into_bytes());
        let signed = format!("{sig}.{payload}");
        assert!(verify_signed_request(secret, &signed));
        assert!(!verify_signed_request(b"other", &signed));
    }

    #[test]
    fn equal_length_mismatch_is_rejected() {
        let secret = b"app-secret";
        let body = b"{\"ok\":true}";
        let mut mac = HmacSha256::new_from_slice(secret).unwrap();
        mac.update(body);
        let mut bytes = mac.finalize().into_bytes().to_vec();
        let flipped = {
            bytes[0] ^= 0xff;
            bytes.clone()
        };
        assert!(!verify_hmac_sha256(secret, body, &flipped));
        assert!(!verify_hmac_sha256(secret, body, &bytes[..8]));
        assert!(constant_time_eq(b"abcdef", b"abcdef"));
        assert!(!constant_time_eq(b"abcdef", b"abcdeg"));
        assert!(!constant_time_eq(b"abcdef", b"abc"));
    }

    fn base64url_encode(bytes: &[u8]) -> String {
        const TABLE: &[u8] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_";
        let mut out = String::new();
        let mut index = 0;
        while index + 3 <= bytes.len() {
            let n = ((bytes[index] as u32) << 16)
                | ((bytes[index + 1] as u32) << 8)
                | (bytes[index + 2] as u32);
            out.push(TABLE[((n >> 18) & 63) as usize] as char);
            out.push(TABLE[((n >> 12) & 63) as usize] as char);
            out.push(TABLE[((n >> 6) & 63) as usize] as char);
            out.push(TABLE[(n & 63) as usize] as char);
            index += 3;
        }
        if bytes.len() - index == 1 {
            let n = (bytes[index] as u32) << 16;
            out.push(TABLE[((n >> 18) & 63) as usize] as char);
            out.push(TABLE[((n >> 12) & 63) as usize] as char);
        } else if bytes.len() - index == 2 {
            let n = ((bytes[index] as u32) << 16) | ((bytes[index + 1] as u32) << 8);
            out.push(TABLE[((n >> 18) & 63) as usize] as char);
            out.push(TABLE[((n >> 12) & 63) as usize] as char);
            out.push(TABLE[((n >> 6) & 63) as usize] as char);
        }
        out
    }
}
