package meta

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"time"

	"convero.example/core-platform/internal/capi"
)

// BuildEventsBody is the production Graph /events document.
// Click identifiers and client network fields stay raw. They are never hashed.
func BuildEventsBody(event capi.Event, amountMinor int) ([]byte, error) {
	user := map[string]any{}
	for name, value := range event.Fields {
		digest, err := capi.HashField(name, value, true)
		if err != nil {
			continue
		}
		user[name] = []string{digest}
	}
	if event.PageID != "" {
		user["page_id"] = event.PageID
	}
	if event.ExternalID != "" {
		user["external_id"] = []string{event.ExternalID}
	}
	custom := map[string]any{"currency": "USD", "value": float64(amountMinor) / 100}
	if event.WABA != "" {
		custom["whatsapp_business_account_id"] = event.WABA
	}
	for key, value := range event.Custom {
		if _, blocked := neverHashCustom(key); blocked {
			custom[key] = value
			continue
		}
		custom[key] = value
	}
	when := event.EventTime
	if when.IsZero() {
		when = time.Unix(0, 0).UTC()
	}
	action := "chat"
	if event.Channel == "web" {
		action = "website"
	}
	body := map[string]any{
		"data": []any{
			map[string]any{
				"event_name":    event.EventName,
				"event_time":    when.Unix(),
				"event_id":      event.EventID,
				"action_source": action,
				"user_data":     user,
				"custom_data":   custom,
			},
		},
	}
	return json.Marshal(body)
}

func neverHashCustom(name string) (struct{}, bool) {
	switch name {
	case "ctwa_clid", "fbp", "fbc", "client_ip_address", "client_user_agent", "ig_sid", "page_scoped_user_id":
		return struct{}{}, true
	default:
		return struct{}{}, false
	}
}

// GraphSender posts the ledger event through GraphClient and refuses a live host with an empty token.
type GraphSender struct {
	Client      *GraphClient
	AmountMinor int
}

func (s GraphSender) Send(ctx context.Context, event capi.Event) error {
	if s.Client == nil {
		return errGraph("graph")
	}
	payload, err := BuildEventsBody(event, s.AmountMinor)
	if err != nil {
		return err
	}
	result, err := s.Client.Dispatch(ctx, event.DatasetID, payload)
	if err != nil {
		return err
	}
	if result.Status < 200 || result.Status >= 300 {
		return errGraph("graph status")
	}
	return nil
}

type graphError string

func (e graphError) Error() string { return string(e) }

func errGraph(text string) error { return graphError(text) }

// ContainsDigest reports whether the payload contains the SHA-256 of value.
func ContainsDigest(payload, value []byte) bool {
	sum := sha256.Sum256(value)
	return bytes.Contains(payload, []byte(hex.EncodeToString(sum[:])))
}
