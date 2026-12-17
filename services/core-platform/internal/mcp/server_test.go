package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func liveTokens() MemoryTokens {
	later := time.Now().Add(time.Hour)
	return MemoryTokens{
		"north-token": {Principal: Principal{WorkspaceID: NorthWorkspace, RegionID: "us-east"}, ExpiresAt: later},
		"south-token": {Principal: Principal{WorkspaceID: SouthWorkspace, RegionID: "eu-central"}, ExpiresAt: later},
		"expired":     {Principal: Principal{WorkspaceID: NorthWorkspace, RegionID: "us-east"}, ExpiresAt: time.Now().Add(-time.Minute)},
		"revoked":     {Principal: Principal{WorkspaceID: NorthWorkspace, RegionID: "us-east"}, ExpiresAt: later, Revoked: true},
	}
}

func TestMCPIsReadOnlyScopedAndRedacted(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, liveTokens(), Fixture{})
	denied := callMCP(t, mux, "north-token", `{"tool":"get_creative_roas","workspace_id":"`+SouthWorkspace+`"}`)
	if denied.Code != http.StatusForbidden {
		t.Fatal(denied.Code)
	}
	if strings.Contains(denied.Body.String(), "Harbor") {
		t.Fatal(denied.Body.String())
	}
	roas := callMCP(t, mux, "north-token", `{"tool":"get_creative_roas"}`)
	if roas.Code != http.StatusOK {
		t.Fatal(roas.Code, roas.Body.String())
	}
	if strings.Contains(roas.Body.String(), "ada@example.com") || strings.Contains(roas.Body.String(), "+15551212000") {
		t.Fatal(roas.Body.String())
	}
	if !strings.Contains(roas.Body.String(), "[redacted]") || !strings.Contains(roas.Body.String(), "Spring") {
		t.Fatal(roas.Body.String())
	}
	for _, tool := range []string{ToolLeakage, ToolTrace, ToolHealth} {
		res := callMCP(t, mux, "north-token", `{"tool":"`+tool+`"}`)
		if res.Code != http.StatusOK {
			t.Fatal(tool, res.Code, res.Body.String())
		}
		if strings.Contains(res.Body.String(), "@") || strings.Contains(res.Body.String(), "+1555") {
			t.Fatal(res.Body.String())
		}
	}
	leak := callMCP(t, mux, "north-token", `{"tool":"get_sales_leakage_audit"}`)
	if !strings.Contains(leak.Body.String(), `"ctwa_clid":""`) {
		t.Fatal(leak.Body.String())
	}
	missing := callMCP(t, mux, "north-token", `{"tool":"send_message"}`)
	if missing.Code != http.StatusNotFound {
		t.Fatal(missing.Code)
	}
	if expired := callMCP(t, mux, "expired", `{"tool":"check_capi_health"}`); expired.Code != http.StatusUnauthorized {
		t.Fatal(expired.Code)
	}
	if revoked := callMCP(t, mux, "revoked", `{"tool":"check_capi_health"}`); revoked.Code != http.StatusUnauthorized {
		t.Fatal(revoked.Code)
	}
}

func callMCP(t *testing.T, mux *http.ServeMux, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	return res
}
