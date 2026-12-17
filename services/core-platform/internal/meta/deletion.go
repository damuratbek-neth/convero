package meta

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strings"
)

type DeletionRecord struct {
	ConfirmationCode string
	RegionID         string
	WorkspaceID      string
	UserID           string
	Status           string
	ShredDEK         bool
	PurgeVault       bool
}

type DeletionStore interface {
	Save(ctx context.Context, row DeletionRecord) error
	Status(ctx context.Context, workspaceID, code string) (string, bool, error)
}

type DeletionHandler struct {
	secret    []byte
	domain    string
	region    string
	workspace string
	store     DeletionStore
}

func NewDeletionHandler(secret []byte, domain, region, workspace string, store DeletionStore) *DeletionHandler {
	return &DeletionHandler{
		secret:    secret,
		domain:    domain,
		region:    region,
		workspace: workspace,
		store:     store,
	}
}

func (h *DeletionHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /compliance/meta/data-deletion", h.post)
	mux.HandleFunc("GET /compliance/meta/data-deletion", h.get)
	mux.HandleFunc("GET /compliance/meta/data-deletion/status", h.get)
}

func (h *DeletionHandler) post(w http.ResponseWriter, r *http.Request) {
	if len(h.secret) == 0 || h.store == nil || h.workspace == "" || h.region == "" {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "secret"})
		return
	}
	signed, err := readSignedRequest(r)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "signed_request"})
		return
	}
	payload, err := ParseSignedRequest(h.secret, signed)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "signature"})
		return
	}
	userID, ok := userID(payload)
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "user_id"})
		return
	}
	code, err := newConfirmationCode()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "code"})
		return
	}
	statusURL, err := deletionStatusURL(h.domain, code)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "domain"})
		return
	}
	row := DeletionRecord{
		ConfirmationCode: code,
		RegionID:         h.region,
		WorkspaceID:      h.workspace,
		UserID:           userID,
		Status:           "queued",
		ShredDEK:         true,
		PurgeVault:       true,
	}
	if err := h.store.Save(r.Context(), row); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "store"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"url": statusURL, "confirmation_code": code})
}

func (h *DeletionHandler) get(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code"})
		return
	}
	if h.store == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]string{"error": "store"})
		return
	}
	status, ok, err := h.store.Status(r.Context(), h.workspace, code)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "store"})
		return
	}
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "status"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"confirmation_code": code, "status": status})
}

func ParseSignedRequest(secret []byte, signed string) (map[string]any, error) {
	parts := strings.Split(signed, ".")
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return nil, errors.New("signed_request")
	}
	sig, err := decodeBase64URL(parts[0])
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(parts[1]))
	if !hmac.Equal(mac.Sum(nil), sig) {
		return nil, errors.New("signature")
	}
	payload, err := decodeBase64URL(parts[1])
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal(payload, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func deletionStatusURL(domain, code string) (string, error) {
	if domain == "" || strings.ContainsAny(domain, "/ \t") || strings.Contains(domain, "://") {
		return "", errors.New("domain")
	}
	return "https://" + domain + "/compliance/meta/data-deletion/status?code=" + url.QueryEscape(code), nil
}

func readSignedRequest(r *http.Request) (string, error) {
	if err := r.ParseForm(); err != nil {
		return "", err
	}
	if value := r.Form.Get("signed_request"); value != "" {
		return value, nil
	}
	var body struct {
		SignedRequest string `json:"signed_request"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		return "", err
	}
	if body.SignedRequest == "" {
		return "", errors.New("signed_request")
	}
	return body.SignedRequest, nil
}

func userID(payload map[string]any) (string, bool) {
	switch value := payload["user_id"].(type) {
	case string:
		if value == "" {
			return "", false
		}
		return value, true
	case float64:
		return strings.TrimSuffix(strings.TrimSuffix(jsonNumber(value), ".0"), ""), true
	default:
		return "", false
	}
}

func jsonNumber(value float64) string {
	encoded, err := json.Marshal(value)
	if err != nil {
		return ""
	}
	return string(encoded)
}

func newConfirmationCode() (string, error) {
	var buf [16]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf[:]), nil
}

func decodeBase64URL(value string) ([]byte, error) {
	if decoded, err := base64.RawURLEncoding.DecodeString(value); err == nil {
		return decoded, nil
	}
	return base64.URLEncoding.DecodeString(value)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}
