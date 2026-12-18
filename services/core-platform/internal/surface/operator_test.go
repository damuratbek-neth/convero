package surface

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOperatorSQLDoesNotReadVault(t *testing.T) {
	if operatorSQLReadsVault() {
		t.Fatal("operator sql reads vault, phone, or email")
	}
}

func TestOperatorSearchOmitsPIIUntilBreakGlass(t *testing.T) {
	store := NewMemoryOperator(map[string]OperatorRecord{
		"ws-1": {WorkspaceID: "ws-1", Name: "North", RegionID: "us-east", TierCents: 12900, NumberStatus: "connected", DeletionStatus: "none"},
	}, map[string]string{"ws-1": "vault-opened"})
	mux := http.NewServeMux()
	RegisterOperator(mux, store, map[string]struct{}{"founder": {}})
	request := httptest.NewRequest(http.MethodGet, "/operator/workspaces?workspace_id=ws-1", nil)
	request.Header.Set("x-operator", "founder")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatal(response.Code, response.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(response.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"phone", "email", "body", "ciphertext", "dek_wrapped", "opened"} {
		if _, ok := body[key]; ok {
			t.Fatalf("pii key %s in %s", key, response.Body.String())
		}
	}
	if body["name"] != "North" || body["tier_cents"] != float64(12900) || body["number_status"] != "connected" {
		t.Fatal(body)
	}
	emergency := httptest.NewRequest(http.MethodGet, "/operator/emergency?workspace_id=ws-1", nil)
	emergency.Header.Set("x-operator", "founder")
	denied := httptest.NewRecorder()
	mux.ServeHTTP(denied, emergency)
	if denied.Code != http.StatusForbidden || strings.Contains(denied.Body.String(), "vault-opened") {
		t.Fatal(denied.Code, denied.Body.String())
	}
	glass := httptest.NewRequest(http.MethodPost, "/operator/break-glass", strings.NewReader(`{"workspace_id":"ws-1","reason":"customer asked","minutes":15}`))
	glass.Header.Set("x-operator", "founder")
	recorded := httptest.NewRecorder()
	mux.ServeHTTP(recorded, glass)
	if recorded.Code != http.StatusOK || !strings.Contains(recorded.Body.String(), "recorded") {
		t.Fatal(recorded.Code, recorded.Body.String())
	}
	opened := httptest.NewRecorder()
	mux.ServeHTTP(opened, emergency)
	if opened.Code != http.StatusOK || !strings.Contains(opened.Body.String(), "vault-opened") {
		t.Fatal(opened.Code, opened.Body.String())
	}
}
