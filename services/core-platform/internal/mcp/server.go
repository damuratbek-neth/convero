package mcp

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"regexp"
	"strings"
)

const (
	ToolROAS    = "get_creative_roas"
	ToolLeakage = "get_sales_leakage_audit"
	ToolTrace   = "inspect_dollar_trace"
	ToolHealth  = "check_capi_health"
)

var (
	emailPattern = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.[A-Za-z]{2,}`)
	phonePattern = regexp.MustCompile(`\+[0-9]{8,15}`)
)

type Principal struct {
	WorkspaceID string
	RegionID    string
}

type TokenStore interface {
	Principal(ctx context.Context, token string) (Principal, error)
}

type Creative struct {
	Name         string `json:"name"`
	SpendCents   int    `json:"spend_cents"`
	RevenueCents int    `json:"revenue_cents"`
	Note         string `json:"note"`
}

type Leakage struct {
	SpendCents          int    `json:"spend_cents"`
	Chats               int    `json:"chats"`
	ResponseSpeedMs     int    `json:"response_speed_ms"`
	DetectedPayments    int    `json:"detected_payments"`
	UnattributedCAPIGap int    `json:"unattributed_capi_gap"`
	CtwaClid            string `json:"ctwa_clid"`
}

type Trace struct {
	Steps   []string `json:"steps"`
	TraceID string   `json:"trace_id"`
}

type Health struct {
	Accepted     int `json:"accepted"`
	DroppedStale int `json:"dropped_stale"`
	HTTP200      int `json:"http_200"`
}

type Reader interface {
	Creatives(workspaceID string) ([]Creative, error)
	Leakage(workspaceID string) (Leakage, error)
	Trace(workspaceID string) (Trace, error)
	Health(workspaceID string) (Health, error)
}

type request struct {
	Tool        string `json:"tool"`
	WorkspaceID string `json:"workspace_id"`
}

func HashToken(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

func Redact(value string) string {
	value = emailPattern.ReplaceAllString(value, "[redacted]")
	value = phonePattern.ReplaceAllString(value, "[redacted]")
	return value
}

func Register(mux *http.ServeMux, tokens TokenStore, data Reader) {
	mux.HandleFunc("POST /mcp", func(w http.ResponseWriter, r *http.Request) {
		token, ok := bearer(r.Header.Get("Authorization"))
		if !ok {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		principal, err := tokens.Principal(r.Context(), token)
		if err != nil || principal.WorkspaceID == "" {
			http.Error(w, "auth", http.StatusUnauthorized)
			return
		}
		var body request
		if err = json.NewDecoder(r.Body).Decode(&body); err != nil {
			http.Error(w, "body", http.StatusBadRequest)
			return
		}
		workspaceID := body.WorkspaceID
		if workspaceID == "" {
			workspaceID = principal.WorkspaceID
		}
		if workspaceID != principal.WorkspaceID {
			http.Error(w, "workspace", http.StatusForbidden)
			return
		}
		payload, err := call(data, body.Tool, workspaceID)
		if err != nil {
			http.Error(w, "tool", http.StatusNotFound)
			return
		}
		encoded, err := json.Marshal(payload)
		if err != nil {
			http.Error(w, "encode", http.StatusInternalServerError)
			return
		}
		var generic any
		if err = json.Unmarshal(encoded, &generic); err != nil {
			http.Error(w, "encode", http.StatusInternalServerError)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(redactValue(generic))
	})
}

func call(data Reader, tool, workspaceID string) (any, error) {
	switch tool {
	case ToolROAS:
		return data.Creatives(workspaceID)
	case ToolLeakage:
		return data.Leakage(workspaceID)
	case ToolTrace:
		return data.Trace(workspaceID)
	case ToolHealth:
		return data.Health(workspaceID)
	default:
		return nil, errors.New("tool")
	}
}

func bearer(header string) (string, bool) {
	name, value, ok := strings.Cut(header, " ")
	if !ok || !strings.EqualFold(name, "Bearer") || value == "" {
		return "", false
	}
	return value, true
}

func redactValue(value any) any {
	switch typed := value.(type) {
	case string:
		return Redact(typed)
	case map[string]any:
		for key, item := range typed {
			typed[key] = redactValue(item)
		}
		return typed
	case []any:
		for index, item := range typed {
			typed[index] = redactValue(item)
		}
		return typed
	default:
		return value
	}
}
