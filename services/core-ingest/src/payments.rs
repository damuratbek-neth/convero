use axum::http::HeaderMap;
use serde_json::Value;

use crate::pii;
use crate::signature;

#[derive(Clone, Default)]
pub struct PaymentSecrets {
    pub stripe: String,
    pub shopify: String,
    pub mercadopago: String,
    pub tap: String,
    pub xendit: String,
    pub paddle: String,
}

impl PaymentSecrets {
    pub fn from_env() -> Self {
        Self {
            stripe: env_secret("STRIPE_WEBHOOK_SECRET"),
            shopify: env_secret("SHOPIFY_WEBHOOK_SECRET"),
            mercadopago: env_secret("MERCADOPAGO_WEBHOOK_SECRET"),
            tap: env_secret("TAP_WEBHOOK_SECRET"),
            xendit: env_secret("XENDIT_WEBHOOK_SECRET"),
            paddle: env_secret("PADDLE_WEBHOOK_SECRET"),
        }
    }

    pub fn get(&self, provider: &str) -> Option<&str> {
        let value = match provider {
            "stripe" => self.stripe.as_str(),
            "shopify" => self.shopify.as_str(),
            "mercadopago" => self.mercadopago.as_str(),
            "tap" => self.tap.as_str(),
            "xendit" => self.xendit.as_str(),
            _ => return None,
        };
        if value.is_empty() { None } else { Some(value) }
    }
}

fn env_secret(name: &str) -> String {
    std::env::var(name).unwrap_or_default()
}

pub fn verify(
    provider: &str,
    secret: &[u8],
    headers: &HeaderMap,
    body: &[u8],
) -> Result<bool, &'static str> {
    match provider {
        "stripe" => Ok(verify_stripe(
            secret,
            header(headers, "stripe-signature"),
            body,
        )),
        "shopify" => Ok(verify_shopify(
            secret,
            header(headers, "x-shopify-hmac-sha256"),
            body,
        )),
        "mercadopago" => Ok(verify_mercadopago(secret, headers, body)),
        "tap" => Ok(verify_hex_header(
            secret,
            header(headers, "hashstring"),
            body,
        )),
        "xendit" => Ok(verify_xendit(
            secret,
            header(headers, "x-callback-token"),
            body,
        )),
        _ => Err("provider"),
    }
}

pub fn verify_paddle(secret: &[u8], header: Option<&str>, body: &[u8]) -> bool {
    let Some(header) = header else {
        return false;
    };
    let mut timestamp = None;
    let mut signature = None;
    for part in header.split(';') {
        let Some((name, value)) = part.trim().split_once('=') else {
            continue;
        };
        if name == "ts" {
            timestamp = Some(value);
        }
        if name == "h1" {
            signature = Some(value);
        }
    }
    let (Some(timestamp), Some(signature)) = (timestamp, signature) else {
        return false;
    };
    let mut message = timestamp.as_bytes().to_vec();
    message.push(b':');
    message.extend_from_slice(body);
    verify_hex_mac(secret, &message, signature)
}

pub fn payment_identity(provider: &str, body: &[u8]) -> String {
    let parsed: Value = serde_json::from_slice(body).unwrap_or(Value::Null);
    if let Some(id) = parsed
        .get("id")
        .and_then(Value::as_str)
        .filter(|value| !value.is_empty())
    {
        return format!("pay:{provider}:{id}");
    }
    if let Some(id) = parsed
        .pointer("/data/id")
        .and_then(Value::as_str)
        .filter(|value| !value.is_empty())
    {
        return format!("pay:{provider}:{id}");
    }
    format!("pay:{provider}:{}", pii::sha256_hex(body))
}

fn verify_stripe(secret: &[u8], header: Option<&str>, body: &[u8]) -> bool {
    let Some(header) = header else {
        return false;
    };
    let mut timestamp = None;
    let mut signatures = Vec::new();
    for part in header.split(',') {
        let Some((name, value)) = part.trim().split_once('=') else {
            continue;
        };
        if name == "t" {
            timestamp = Some(value);
        }
        if name == "v1" {
            signatures.push(value);
        }
    }
    let Some(timestamp) = timestamp else {
        return false;
    };
    let mut message = timestamp.as_bytes().to_vec();
    message.push(b'.');
    message.extend_from_slice(body);
    signatures
        .iter()
        .any(|signature| verify_hex_mac(secret, &message, signature))
}

fn verify_shopify(secret: &[u8], header: Option<&str>, body: &[u8]) -> bool {
    let Some(header) = header else {
        return false;
    };
    let Ok(mac) = standard_base64_decode(header.trim()) else {
        return false;
    };
    signature::verify_hmac_sha256(secret, body, &mac)
}

fn verify_mercadopago(secret: &[u8], headers: &HeaderMap, body: &[u8]) -> bool {
    let Some(signature) = header(headers, "x-signature") else {
        return false;
    };
    let Some(request_id) = header(headers, "x-request-id") else {
        return false;
    };
    let Some(id) = data_id(body) else {
        return false;
    };
    let mut timestamp = None;
    let mut digest = None;
    for part in signature.split(',') {
        let Some((name, value)) = part.trim().split_once('=') else {
            continue;
        };
        if name == "ts" {
            timestamp = Some(value);
        }
        if name == "v1" {
            digest = Some(value);
        }
    }
    let (Some(timestamp), Some(digest)) = (timestamp, digest) else {
        return false;
    };
    let manifest = format!("id:{id};request-id:{request_id};ts:{timestamp};");
    verify_hex_mac(secret, manifest.as_bytes(), digest)
}

/// Xendit's published callback compares `x-callback-token` to a static secret.
/// This also accepts hex HMAC-SHA256 of the raw body in that same header.
fn verify_xendit(secret: &[u8], token: Option<&str>, body: &[u8]) -> bool {
    let Some(token) = token else {
        return false;
    };
    let static_ok = signature::constant_time_eq(token.as_bytes(), secret);
    let hmac_ok = match hex::decode(token.trim()) {
        Ok(mac) => signature::verify_hmac_sha256(secret, body, &mac),
        Err(_) => false,
    };
    static_ok | hmac_ok
}

fn verify_hex_header(secret: &[u8], header: Option<&str>, body: &[u8]) -> bool {
    let Some(header) = header else {
        return false;
    };
    verify_hex_mac(secret, body, header.trim())
}

fn verify_hex_mac(secret: &[u8], message: &[u8], encoded: &str) -> bool {
    let Ok(mac) = hex::decode(encoded) else {
        return false;
    };
    signature::verify_hmac_sha256(secret, message, &mac)
}

fn data_id(body: &[u8]) -> Option<String> {
    let value: Value = serde_json::from_slice(body).ok()?;
    match value.pointer("/data/id")? {
        Value::String(text) => Some(text.to_ascii_lowercase()),
        Value::Number(number) => Some(number.to_string()),
        _ => None,
    }
}

fn header<'a>(headers: &'a HeaderMap, name: &str) -> Option<&'a str> {
    headers.get(name).and_then(|value| value.to_str().ok())
}

fn standard_base64_decode(input: &str) -> Result<Vec<u8>, ()> {
    fn value(byte: u8) -> Result<u8, ()> {
        match byte {
            b'A'..=b'Z' => Ok(byte - b'A'),
            b'a'..=b'z' => Ok(byte - b'a' + 26),
            b'0'..=b'9' => Ok(byte - b'0' + 52),
            b'+' => Ok(62),
            b'/' => Ok(63),
            _ => Err(()),
        }
    }
    let filtered: Vec<u8> = input
        .bytes()
        .filter(|byte| *byte != b'=' && !byte.is_ascii_whitespace())
        .collect();
    let mut bytes = Vec::new();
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
    use axum::http::{HeaderName, HeaderValue};
    use hmac::{Hmac, KeyInit, Mac};
    use sha2::Sha256;

    fn headers(pairs: &[(&str, &str)]) -> HeaderMap {
        let mut map = HeaderMap::new();
        for (name, value) in pairs {
            map.insert(
                HeaderName::from_bytes(name.as_bytes()).unwrap(),
                HeaderValue::from_str(value).unwrap(),
            );
        }
        map
    }

    fn hex_mac(secret: &[u8], message: &[u8]) -> String {
        let mut mac = Hmac::<Sha256>::new_from_slice(secret).unwrap();
        mac.update(message);
        hex::encode(mac.finalize().into_bytes())
    }

    #[test]
    fn stripe_signs_timestamp_and_body() {
        let secret = b"whsec";
        let body = br#"{"id":"evt_1"}"#;
        let digest = hex_mac(
            secret,
            format!("1700000000.{}", std::str::from_utf8(body).unwrap()).as_bytes(),
        );
        let map = headers(&[("stripe-signature", &format!("t=1700000000,v1={digest}"))]);
        assert!(verify("stripe", secret, &map, body).unwrap());
        assert!(!verify("stripe", secret, &HeaderMap::new(), body).unwrap());
        assert_eq!(payment_identity("stripe", body), "pay:stripe:evt_1");
    }

    #[test]
    fn shopify_uses_standard_base64() {
        let secret = b"shop";
        let body = b"{}";
        let mut mac = Hmac::<Sha256>::new_from_slice(secret).unwrap();
        mac.update(body);
        let encoded = standard_base64_encode(&mac.finalize().into_bytes());
        let map = headers(&[("x-shopify-hmac-sha256", &encoded)]);
        assert!(verify("shopify", secret, &map, body).unwrap());
        assert!(verify("unknown", secret, &map, body).is_err());
    }

    #[test]
    fn mercadopago_lowercases_the_data_id() {
        let secret = b"mp";
        let body = br#"{"data":{"id":"ABC"}}"#;
        let digest = hex_mac(secret, b"id:abc;request-id:req-1;ts:1700000000;");
        let map = headers(&[
            ("x-signature", &format!("ts=1700000000,v1={digest}")),
            ("x-request-id", "req-1"),
        ]);
        assert!(verify("mercadopago", secret, &map, body).unwrap());
    }

    #[test]
    fn tap_paddle_and_xendit() {
        let secret = b"tap-secret";
        let body = br#"{"id":"chg_1"}"#;
        let digest = hex_mac(secret, body);
        let map = headers(&[("hashstring", &digest)]);
        assert!(verify("tap", secret, &map, body).unwrap());
        assert!(verify_paddle(
            secret,
            Some(&format!(
                "ts=1700000000;h1={}",
                hex_mac(secret, b"1700000000:{}")
            )),
            b"{}"
        ));
        let static_headers = headers(&[("x-callback-token", "tap-secret")]);
        assert!(verify("xendit", secret, &static_headers, body).unwrap());
        let hmac_headers = headers(&[("x-callback-token", &digest)]);
        assert!(verify("xendit", secret, &hmac_headers, body).unwrap());
        assert!(!verify("xendit", secret, &HeaderMap::new(), body).unwrap());
    }

    fn standard_base64_encode(bytes: &[u8]) -> String {
        const TABLE: &[u8] = b"ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/";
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
        let rest = bytes.len() - index;
        if rest == 1 {
            let n = (bytes[index] as u32) << 16;
            out.push(TABLE[((n >> 18) & 63) as usize] as char);
            out.push(TABLE[((n >> 12) & 63) as usize] as char);
            out.push('=');
            out.push('=');
        } else if rest == 2 {
            let n = ((bytes[index] as u32) << 16) | ((bytes[index + 1] as u32) << 8);
            out.push(TABLE[((n >> 18) & 63) as usize] as char);
            out.push(TABLE[((n >> 12) & 63) as usize] as char);
            out.push(TABLE[((n >> 6) & 63) as usize] as char);
            out.push('=');
        }
        out
    }
}
