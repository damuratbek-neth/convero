package mcp

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMCPIsReadOnlyScopedAndRedacted(t *testing.T) {
	mux := http.NewServeMux()
	Register(mux, MemoryTokens{
		"north-token": {WorkspaceID: NorthWorkspace, RegionID: "us-east"},
		"south-token": {WorkspaceID: SouthWorkspace, RegionID: "eu-central"},
	}, Fixture{})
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
}

func callMCP(t *testing.T, mux *http.ServeMux, token, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, "/mcp", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+token)
	res := httptest.NewRecorder()
	mux.ServeHTTP(res, req)
	return res
}
