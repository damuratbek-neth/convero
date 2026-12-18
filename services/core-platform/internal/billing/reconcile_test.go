package billing

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func eventJSON(id, kind, provider, workspace, amount, status string) []byte {
	body := map[string]any{
		"event_id":   id,
		"event_type": kind,
		"data": map[string]any{
			"id":     provider,
			"status": status,
			"custom_data": map[string]string{
				"workspace_id": workspace,
				"region_id":    "us-east",
			},
		},
	}
	if amount != "" {
		body["data"].(map[string]any)["items"] = []any{
			map[string]any{"price": map[string]any{"unit_price": map[string]any{"amount": amount}}},
		}
	}
	raw, err := json.Marshal(body)
	if err != nil {
		panic(err)
	}
	return raw
}

func TestReconcileIsIdempotentAndMapsQuotas(t *testing.T) {
	store := NewMemory()
	workspace := "44444444-4444-4444-4444-444444444444"
	kinds := []struct {
		id     string
		kind   string
		amount string
		status string
	}{
		{"evt-created", "subscription.created", "4900", "active"},
		{"evt-created", "subscription.created", "4900", "active"},
		{"evt-updated", "subscription.updated", "12900", "active"},
		{"evt-due", "subscription.past_due", "", "past_due"},
		{"evt-paid", "transaction.completed", "24900", "completed"},
		{"evt-cancel", "subscription.canceled", "", "canceled"},
	}
	var last Result
	for _, item := range kinds {
		result, err := Reconcile(context.Background(), store, eventJSON(item.id, item.kind, "sub_1", workspace, item.amount, item.status))
		if err != nil {
			t.Fatal(item.kind, err)
		}
		last = result
	}
	if !last.Duplicate && last.Status != "canceled" {
		t.Fatalf("%+v", last)
	}
	if last.ConversationQuota != 40000 || last.WorkspaceQuota != 8 || last.TierCents != 24900 {
		t.Fatalf("quota %+v", last)
	}
	again, err := Reconcile(context.Background(), store, eventJSON("evt-created", "subscription.created", "sub_1", workspace, "4900", "active"))
	if err != nil || !again.Duplicate || again.Status != "canceled" || again.ConversationQuota != 40000 {
		t.Fatalf("duplicate replay %+v %v", again, err)
	}
	saved, ok, err := store.Load(context.Background(), "sub_1")
	if err != nil || !ok || saved.Status != "canceled" || saved.ConversationQuota != 40000 {
		t.Fatalf("stored %+v %v", saved, err)
	}
}

func TestUnknownTierAndUnsignedEventLeaveTheRowAlone(t *testing.T) {
	store := NewMemory()
	workspace := "44444444-4444-4444-4444-444444444444"
	if _, err := Reconcile(context.Background(), store, eventJSON("evt-known", "subscription.created", "sub_keep", workspace, "12900", "active")); err != nil {
		t.Fatal(err)
	}
	if _, err := Reconcile(context.Background(), store, eventJSON("evt-odd", "subscription.created", "sub_odd", workspace, "123", "active")); err == nil {
		t.Fatal("unknown tier created a row")
	}
	if _, ok, err := store.Load(context.Background(), "sub_odd"); err != nil || ok {
		t.Fatalf("unknown tier row ok=%v err=%v", ok, err)
	}
	mux := http.NewServeMux()
	Register(mux, store, "paddle-secret")
	lower := eventJSON("evt-lower", "subscription.updated", "sub_keep", workspace, "4900", "active")
	req := httptest.NewRequest(http.MethodPost, "/billing/paddle", strings.NewReader(string(lower)))
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatal(res.Code)
	}
	saved, ok, err := store.Load(context.Background(), "sub_keep")
	if err != nil || !ok || saved.TierCents != 12900 {
		t.Fatalf("tier changed %+v %v", saved, err)
	}
}

func TestPaddleHTTPRejectsABadSignature(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, NewMemory(), "paddle-secret")
	body := eventJSON("evt-http", "subscription.created", "sub_http", "44444444-4444-4444-4444-444444444444", "69900", "active")
	req := httptest.NewRequest(http.MethodPost, "/billing/paddle", strings.NewReader(string(body)))
	req.Header.Set("Paddle-Signature", "ts=1;h1=00")
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusUnauthorized {
		t.Fatal(res.Code)
	}
	mac := hmac.New(sha256.New, []byte("paddle-secret"))
	_, _ = mac.Write([]byte("1"))
	_, _ = mac.Write([]byte(":"))
	_, _ = mac.Write(body)
	req = httptest.NewRequest(http.MethodPost, "/billing/paddle", strings.NewReader(string(body)))
	req.Header.Set("Paddle-Signature", "ts=1;h1="+hex.EncodeToString(mac.Sum(nil)))
	res = httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	if res.Code != http.StatusOK {
		t.Fatal(res.Code, res.Body.String())
	}
	payload, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(payload), strconv.Itoa(400000)) {
		t.Fatal(string(payload))
	}
}
