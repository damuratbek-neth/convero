package meta

import (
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
	queue := NewMemoryQueue()
	handler := NewDeletionHandler(secret, "status.test", queue)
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
	jobs := queue.Jobs()
	if len(jobs) != 1 || !jobs[0].ShredDEK || !jobs[0].PurgeVault || jobs[0].UserID != "user-1" {
		t.Fatalf("job %#v", jobs)
	}

	statusReq := httptest.NewRequest(http.MethodGet, "/compliance/meta/data-deletion/status?code="+jobs[0].ConfirmationCode, nil)
	statusRes := httptest.NewRecorder()
	mux.ServeHTTP(statusRes, statusReq)
	if statusRes.Code != http.StatusOK || !strings.Contains(statusRes.Body.String(), `"status":"queued"`) {
		t.Fatalf("lookup %d %s", statusRes.Code, statusRes.Body.String())
	}

	samePath := httptest.NewRequest(http.MethodGet, "/compliance/meta/data-deletion?code="+jobs[0].ConfirmationCode, nil)
	sameRes := httptest.NewRecorder()
	mux.ServeHTTP(sameRes, samePath)
	if sameRes.Code != http.StatusOK {
		t.Fatalf("same path %d", sameRes.Code)
	}
}

func TestBadSignedRequestIsRejected(t *testing.T) {
	handler := NewDeletionHandler([]byte("app-secret"), "status.test", NewMemoryQueue())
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
