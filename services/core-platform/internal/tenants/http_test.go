package tenants

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestStrangerWithoutMembershipGetsAnEmptyList(t *testing.T) {
	mux := http.NewServeMux()
	RegisterMembership(mux, NewMemoryMembership(map[string][]Membership{
		"owner-a": {{WorkspaceID: "ws-a", RegionID: "us-east", Seat: "owner"}},
	}))
	request := httptest.NewRequest(http.MethodGet, "/tenants/membership?subject=stranger", nil)
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatal(response.Code)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(body), "email") || strings.Contains(string(body), "ws-a") {
		t.Fatal(string(body))
	}
	var parsed struct {
		Membership []Membership `json:"membership"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		t.Fatal(err)
	}
	if len(parsed.Membership) != 0 {
		t.Fatal(parsed.Membership)
	}
}
