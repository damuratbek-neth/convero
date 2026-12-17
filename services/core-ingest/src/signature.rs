use hmac::{Hmac, KeyInit, Mac};
use sha2::Sha256;

type HmacSha256 = Hmac<Sha256>;

pub fn verify_meta_signature(secret: &[u8], body: &[u8], header: &str) -> bool {
    let Some(encoded) = header.strip_prefix("sha256=") else {
        return false;
    };
    let Ok(provided) = hex::decode(encoded) else {
        return false;
    };
    let Ok(mut mac) = HmacSha256::new_from_slice(secret) else {
        return false;
    };
    mac.update(body);
    mac.verify_slice(&provided).is_ok()
}

pub fn verify_signed_request(secret: &[u8], signed_request: &str) -> bool {
    let Some((encoded_sig, payload)) = signed_request.split_once('.') else {
        return false;
    };
    let Ok(sig) = base64url_decode(encoded_sig) else {
        return false;
    };
    let Ok(mut mac) = HmacSha256::new_from_slice(secret) else {
        return false;
    };
    mac.update(payload.as_bytes());
    mac.verify_slice(&sig).is_ok()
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
