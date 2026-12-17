package attribution

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestXRayReadsScopedRowsAndLeavesCtwaEmpty(t *testing.T) {
	var seen string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		seen = string(body)
		if r.URL.Query().Get("param_ws") != "11111111-1111-1111-1111-111111111111" {
			t.Fatalf("workspace %s", r.URL.Query().Get("param_ws"))
		}
		if strings.Contains(seen, "ctwa_clid") {
			t.Fatal(seen)
		}
		_, _ = w.Write([]byte("{\"spend\":120000,\"chats\":40}\n"))
	}))
	defer server.Close()
	client := NewClient(server.URL, "", "")
	row, err := client.XRay(context.Background(), "11111111-1111-1111-1111-111111111111", "us-east")
	if err != nil {
		t.Fatal(err)
	}
	if row.SpendCents != 120000 || row.Chats != 40 || row.CtwaClid != "" {
		t.Fatalf("%+v", row)
	}
	if !strings.Contains(seen, "{ws:UUID}") || !strings.Contains(seen, "{region:String}") {
		t.Fatal(seen)
	}
}
