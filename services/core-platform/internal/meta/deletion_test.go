package meta

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestSignedRequestAndStatus(t *testing.T) {
	secret := []byte("app-secret")
	store := NewMemoryDeletionStore()
	const workspace = "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"
	handler := NewDeletionHandler(secret, "status.test", "us-east", workspace, store)
	mux := http.NewServeMux()
	handler.Register(mux)

	signed := signRequest(t, secret, `{"user_id":"user-1"}`)
	form := url.Values{"signed_request": {signed}}
	request := httptest.NewRequest(http.MethodPost, "/compliance/meta/data-deletion", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK {
		t.Fatalf("status %d body %s", response.Code, response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"url":"https://status.test/compliance/meta/data-deletion/status?code=`) {
		t.Fatalf("url %s", response.Body.String())
	}
	if !strings.Contains(response.Body.String(), `"confirmation_code"`) {
		t.Fatalf("code %s", response.Body.String())
	}
	rows := store.Records()
	if len(rows) != 1 || !rows[0].ShredDEK || !rows[0].PurgeVault || rows[0].UserID != "user-1" || rows[0].Status != "queued" {
		t.Fatalf("row %#v", rows)
	}
	if !strings.HasPrefix(response.Body.String(), "{") || !strings.Contains(response.Body.String(), "https://status.test/") {
		t.Fatalf("url %s", response.Body.String())
	}

	statusReq := httptest.NewRequest(http.MethodGet, "/compliance/meta/data-deletion/status?code="+rows[0].ConfirmationCode, nil)
	statusRes := httptest.NewRecorder()
	mux.ServeHTTP(statusRes, statusReq)
	if statusRes.Code != http.StatusOK || !strings.Contains(statusRes.Body.String(), `"status":"queued"`) {
		t.Fatalf("lookup %d %s", statusRes.Code, statusRes.Body.String())
	}

	samePath := httptest.NewRequest(http.MethodGet, "/compliance/meta/data-deletion?code="+rows[0].ConfirmationCode, nil)
	sameRes := httptest.NewRecorder()
	mux.ServeHTTP(sameRes, samePath)
	if sameRes.Code != http.StatusOK {
		t.Fatalf("same path %d", sameRes.Code)
	}
}

type memoryDirectory struct {
	matches  []CellMatch
	shredded []string
}

func (d *memoryDirectory) Matches(context.Context, string, string) ([]CellMatch, error) {
	return d.matches, nil
}

func (d *memoryDirectory) Shred(_ context.Context, workspaceID string) error {
	d.shredded = append(d.shredded, workspaceID)
	return nil
}

func TestDeletionCoversEveryWorkspaceInTheCell(t *testing.T) {
	secret := []byte("app-secret")
	store := NewMemoryDeletionStore()
	dir := &memoryDirectory{matches: []CellMatch{
		{WorkspaceID: "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", RegionID: "us-east"},
		{WorkspaceID: "bbbbbbbb-bbbb-bbbb-bbbb-bbbbbbbbbbbb", RegionID: "us-east"},
	}}
	handler := NewDeletionHandler(secret, "status.test", "us-east", "", store).WithDirectory(dir)
	mux := http.NewServeMux()
	handler.Register(mux)
	signed := signRequest(t, secret, `{"user_id":"user-1"}`)
	form := url.Values{"signed_request": {signed}}
	request := httptest.NewRequest(http.MethodPost, "/compliance/meta/data-deletion", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusOK || len(store.Records()) != 2 || len(dir.shredded) != 2 {
		t.Fatalf("status %d rows %#v shred %#v", response.Code, store.Records(), dir.shredded)
	}
	bad := url.Values{"signed_request": {"aaaa.eyJ1c2VyX2lkIjoidXNlci0xIn0"}}
	before := len(store.Records())
	badReq := httptest.NewRequest(http.MethodPost, "/compliance/meta/data-deletion", strings.NewReader(bad.Encode()))
	badReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	badRes := httptest.NewRecorder()
	mux.ServeHTTP(badRes, badReq)
	if badRes.Code != http.StatusBadRequest || len(store.Records()) != before {
		t.Fatalf("bad %d rows %d", badRes.Code, len(store.Records()))
	}
}

func TestDomainWithSchemeDoesNotBuildAURL(t *testing.T) {
	if _, err := deletionStatusURL("https://status.test", "abc"); err == nil {
		t.Fatal("scheme was accepted")
	}
	if _, err := deletionStatusURL("status.test/path", "abc"); err == nil {
		t.Fatal("slash was accepted")
	}
}

func TestBadSignedRequestIsRejected(t *testing.T) {
	handler := NewDeletionHandler([]byte("app-secret"), "status.test", "us-east", "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa", NewMemoryDeletionStore())
	mux := http.NewServeMux()
	handler.Register(mux)
	form := url.Values{"signed_request": {"aaaa.eyJ1c2VyX2lkIjoidXNlci0xIn0"}}
	request := httptest.NewRequest(http.MethodPost, "/compliance/meta/data-deletion", strings.NewReader(form.Encode()))
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	response := httptest.NewRecorder()
	mux.ServeHTTP(response, request)
	if response.Code != http.StatusBadRequest {
		t.Fatalf("status %d", response.Code)
	}
	missing := httptest.NewRequest(http.MethodGet, "/compliance/meta/data-deletion/status?code=missing", nil)
	missingRes := httptest.NewRecorder()
	mux.ServeHTTP(missingRes, missing)
	if missingRes.Code != http.StatusNotFound {
		t.Fatalf("missing %d", missingRes.Code)
	}
}

func signRequest(t *testing.T, secret []byte, payload string) string {
	t.Helper()
	encoded := base64.RawURLEncoding.EncodeToString([]byte(payload))
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(encoded))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return sig + "." + encoded
}
