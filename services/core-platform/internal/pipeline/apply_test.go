package pipeline

import (
	"testing"
	"time"
)

func TestApplyRoutesSignals(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	dispatch, err := Apply("revenue.signals.detected", []byte(`{"action":"dispatch","confidence":0.96,"workspace_id":"11111111-1111-1111-1111-111111111111","region_id":"us-east","wamid":"wamid.1","source":"pix"}`), now)
	if err != nil || !dispatch.Dispatch || dispatch.Confidence != 0.96 {
		t.Fatal(err, dispatch)
	}
	hitl, err := Apply("revenue.signals.detected", []byte(`{"action":"hitl","confidence":0.78,"wamid":"wamid.2"}`), now)
	if err != nil || !hitl.Hitl {
		t.Fatal(err, hitl)
	}
	ignored, err := Apply("meta.webhooks.raw", []byte(`{"entry":[{"changes":[{"value":{"messages":[{"id":"wamid.3","text":{"body":"I will pay next week"}}]}}]}]}`), now)
	if err != nil || !ignored.Ignore {
		t.Fatal(err, ignored)
	}
	old := now.Add(-16 * time.Minute).Unix()
	body := []byte(`{"entry":[{"changes":[{"value":{"messages":[{"id":"wamid.4","timestamp":"` + itoa(old) + `","text":{"body":"how much is it?"}}]}}]}]}`)
	leak, err := Apply("meta.webhooks.raw", body, now)
	if err != nil || !leak.Leakage {
		t.Fatal(err, leak)
	}
	echo, err := Apply("meta.webhooks.raw", []byte(`{"entry":[{"changes":[{"field":"smb_message_echoes","value":{"messages":[{"id":"wamid.5"}]}}]}]}`), now)
	if err != nil || !echo.Heartbeat {
		t.Fatal(err, echo)
	}
	seen := NewSeen()
	if seen.Observe("wamid.1", "phash") || !seen.Observe("wamid.1", "") {
		t.Fatal("dedup")
	}
}

func itoa(value int64) string {
	if value == 0 {
		return "0"
	}
	var digits []byte
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}
