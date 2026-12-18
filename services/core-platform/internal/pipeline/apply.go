package pipeline

import (
	"encoding/json"
	"strings"
	"time"
)

type Effect struct {
	Heartbeat   bool
	Leakage     bool
	Ignore      bool
	Suppress    bool
	Dispatch    bool
	Hitl        bool
	Paddle      bool
	Confidence  float64
	WorkspaceID string
	RegionID    string
	EventID     string
	Source      string
	AmountMinor int
	Text        string
	Body        []byte
}

type Seen struct {
	Wamids map[string]struct{}
	PHash  map[string]struct{}
}

func NewSeen() Seen {
	return Seen{Wamids: map[string]struct{}{}, PHash: map[string]struct{}{}}
}

func (s Seen) Observe(wamid, phash string) bool {
	if wamid != "" {
		if _, ok := s.Wamids[wamid]; ok {
			return true
		}
		s.Wamids[wamid] = struct{}{}
	}
	if phash != "" {
		if _, ok := s.PHash[phash]; ok {
			return true
		}
		s.PHash[phash] = struct{}{}
	}
	return false
}

func Apply(topic string, payload []byte, now time.Time) (Effect, error) {
	var body map[string]any
	if err := json.Unmarshal(payload, &body); err != nil {
		return Effect{}, err
	}
	wrapperWorkspace := stringField(body, "workspace_id")
	wrapperRegion := stringField(body, "region_id")
	if nested, ok := body["payload"].(map[string]any); ok {
		body = nested
	}
	effect := Effect{Body: payload, WorkspaceID: stringField(body, "workspace_id"), RegionID: stringField(body, "region_id")}
	if effect.WorkspaceID == "" {
		effect.WorkspaceID = wrapperWorkspace
	}
	if effect.RegionID == "" {
		effect.RegionID = wrapperRegion
	}
	if topic == "revenue.signals.detected" && stringField(body, "event_type") != "" {
		raw, err := json.Marshal(body)
		if err != nil {
			return Effect{}, err
		}
		effect.Body = raw
		effect.Paddle = true
		effect.WorkspaceID = dig(body, "data", "custom_data", "workspace_id")
		effect.RegionID = dig(body, "data", "custom_data", "region_id")
		effect.EventID = stringField(body, "event_id")
		return effect, nil
	}
	if topic == "revenue.signals.detected" {
		effect.Confidence = floatField(body, "confidence")
		effect.EventID = stringField(body, "wamid")
		effect.Source = stringField(body, "source")
		effect.AmountMinor = int(floatField(body, "amount_minor"))
		effect.Text = stringField(body, "text")
		switch stringField(body, "action") {
		case "dispatch":
			effect.Dispatch = true
		case "hitl":
			effect.Hitl = true
		case "suppress":
			effect.Suppress = true
		default:
			effect.Ignore = true
		}
		return effect, nil
	}
	raw, _ := json.Marshal(body)
	text := strings.ToLower(string(raw))
	if strings.Contains(text, "smb_message_echoes") {
		effect.Heartbeat = true
	}
	if strings.Contains(text, "i will pay next week") {
		effect.Ignore = true
	}
	if strings.Contains(text, "how much") {
		stamp := int64(floatField(body, "timestamp"))
		if stamp == 0 {
			stamp = messageTime(body)
		}
		if stamp > 0 && now.Sub(time.Unix(stamp, 0)) > 15*time.Minute {
			effect.Leakage = true
		}
	}
	effect.EventID = messageID(body)
	return effect, nil
}

func stringField(body map[string]any, key string) string {
	value, _ := body[key].(string)
	return value
}

func floatField(body map[string]any, key string) float64 {
	switch value := body[key].(type) {
	case float64:
		return value
	default:
		return 0
	}
}

func dig(body map[string]any, keys ...string) string {
	var current any = body
	for _, key := range keys {
		next, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current = next[key]
	}
	value, _ := current.(string)
	return value
}

func messageID(body map[string]any) string {
	entries, _ := body["entry"].([]any)
	for _, entry := range entries {
		object, _ := entry.(map[string]any)
		changes, _ := object["changes"].([]any)
		for _, change := range changes {
			value, _ := change.(map[string]any)["value"].(map[string]any)
			messages, _ := value["messages"].([]any)
			for _, message := range messages {
				if id, ok := message.(map[string]any)["id"].(string); ok {
					return id
				}
			}
		}
	}
	return ""
}

func messageTime(body map[string]any) int64 {
	entries, _ := body["entry"].([]any)
	for _, entry := range entries {
		object, _ := entry.(map[string]any)
		changes, _ := object["changes"].([]any)
		for _, change := range changes {
			value, _ := change.(map[string]any)["value"].(map[string]any)
			messages, _ := value["messages"].([]any)
			for _, message := range messages {
				switch stamp := message.(map[string]any)["timestamp"].(type) {
				case string:
					var parsed int64
					for _, char := range stamp {
						if char < '0' || char > '9' {
							return 0
						}
						parsed = parsed*10 + int64(char-'0')
					}
					return parsed
				case float64:
					return int64(stamp)
				}
			}
		}
	}
	return 0
}
