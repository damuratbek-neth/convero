use serde_json::Value;

use crate::idempotency;

#[derive(Debug, Default)]
pub struct MessagingEvent {
    pub wamid: Option<String>,
    pub platform_message_id: Option<String>,
    pub phone_number_id: Option<String>,
    pub sender_id: String,
    pub recipient_id: String,
    pub timestamp: String,
    pub body: String,
    pub instagram: bool,
}

pub fn parse_messaging(payload: &Value) -> MessagingEvent {
    let mut event = MessagingEvent {
        instagram: payload.get("object").and_then(Value::as_str) == Some("instagram"),
        ..MessagingEvent::default()
    };
    let Some(entries) = payload.get("entry").and_then(Value::as_array) else {
        return event;
    };
    for entry in entries {
        if event.recipient_id.is_empty()
            && let Some(id) = entry.get("id").and_then(Value::as_str)
        {
            event.recipient_id = id.to_string();
        }
        if let Some(changes) = entry.get("changes").and_then(Value::as_array) {
            for change in changes {
                let Some(value) = change.get("value") else {
                    continue;
                };
                if let Some(phone) = value
                    .pointer("/metadata/phone_number_id")
                    .and_then(Value::as_str)
                {
                    event.phone_number_id = Some(phone.to_string());
                }
                if let Some(message) = value
                    .get("messages")
                    .and_then(Value::as_array)
                    .and_then(|messages| messages.first())
                {
                    fill_whatsapp(&mut event, message);
                }
            }
        }
        if let Some(item) = entry
            .get("messaging")
            .and_then(Value::as_array)
            .and_then(|items| items.first())
        {
            fill_messaging(&mut event, item);
        }
    }
    event
}

pub fn event_identity(event: &MessagingEvent) -> Result<String, &'static str> {
    if let Some(id) = nonempty(event.wamid.as_deref()) {
        return Ok(format!("wamid:{id}"));
    }
    if let Some(id) = nonempty(event.platform_message_id.as_deref()) {
        return Ok(format!("mid:{id}"));
    }
    if event.instagram
        && (!event.sender_id.is_empty() || !event.recipient_id.is_empty() || !event.body.is_empty())
    {
        let fingerprint = idempotency::ig_echo_fingerprint(
            &event.sender_id,
            &event.recipient_id,
            &event.timestamp,
            &event.body,
        );
        return Ok(format!("ig:{fingerprint}"));
    }
    Err("message id")
}

pub fn record_key(event: &MessagingEvent) -> Result<String, &'static str> {
    if let Some(phone) = event
        .phone_number_id
        .as_deref()
        .filter(|value| !value.is_empty())
    {
        return Ok(phone.to_string());
    }
    if event.instagram && !event.recipient_id.is_empty() {
        return Ok(event.recipient_id.clone());
    }
    Err("phone_number_id")
}

fn fill_whatsapp(event: &mut MessagingEvent, message: &Value) {
    if let Some(id) = message.get("id").and_then(Value::as_str) {
        event.wamid = Some(id.to_string());
    }
    if let Some(sender) = message.get("from").and_then(Value::as_str) {
        event.sender_id = sender.to_string();
    }
    if let Some(timestamp) = message.get("timestamp") {
        event.timestamp = as_text(timestamp);
    }
    if let Some(text) = message.pointer("/text/body").and_then(Value::as_str) {
        event.body = text.to_string();
    }
}

fn fill_messaging(event: &mut MessagingEvent, item: &Value) {
    if let Some(sender) = item.pointer("/sender/id").and_then(Value::as_str) {
        event.sender_id = sender.to_string();
    }
    if let Some(recipient) = item.pointer("/recipient/id").and_then(Value::as_str) {
        event.recipient_id = recipient.to_string();
    }
    if let Some(timestamp) = item.get("timestamp") {
        event.timestamp = as_text(timestamp);
    }
    if let Some(message) = item.get("message") {
        if let Some(mid) = message.get("mid").and_then(Value::as_str) {
            event.platform_message_id = Some(mid.to_string());
        }
        if let Some(text) = message.get("text").and_then(Value::as_str) {
            event.body = text.to_string();
        }
    }
}

fn as_text(value: &Value) -> String {
    match value {
        Value::String(text) => text.clone(),
        Value::Number(number) => number.to_string(),
        _ => String::new(),
    }
}

fn nonempty(value: Option<&str>) -> Option<&str> {
    value.filter(|item| !item.is_empty())
}
