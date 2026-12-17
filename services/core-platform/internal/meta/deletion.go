package meta

import (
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
	"sync"
)

type DeletionJob struct {
	ConfirmationCode string
	UserID           string
	ShredDEK         bool
	PurgeVault       bool
}

type DeletionQueue interface {
	Enqueue(job DeletionJob) error
}

type MemoryQueue struct {
	mu   sync.Mutex
	jobs []DeletionJob
}

func NewMemoryQueue() *MemoryQueue {
	return &MemoryQueue{}
}

func (q *MemoryQueue) Enqueue(job DeletionJob) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	q.jobs = append(q.jobs, job)
	return nil
}

func (q *MemoryQueue) Jobs() []DeletionJob {
	q.mu.Lock()
	defer q.mu.Unlock()
	out := make([]DeletionJob, len(q.jobs))
	copy(out, q.jobs)
	return out
}

type DeletionHandler struct {
	secret []byte
	domain string
	queue  DeletionQueue
	mu     sync.Mutex
	status map[string]string
}

func NewDeletionHandler(secret []byte, domain string, queue DeletionQueue) *DeletionHandler {
	return &DeletionHandler{
		secret: secret,
		domain: domain,
		queue:  queue,
		status: map[string]string{},
	}
}

func (h *DeletionHandler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /compliance/meta/data-deletion", h.post)
	mux.HandleFunc("GET /compliance/meta/data-deletion", h.get)
	mux.HandleFunc("GET /compliance/meta/data-deletion/status", h.get)
}

func (h *DeletionHandler) post(w http.ResponseWriter, r *http.Request) {
	if len(h.secret) == 0 || h.queue == nil {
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
	job := DeletionJob{ConfirmationCode: code, UserID: userID, ShredDEK: true, PurgeVault: true}
	if err := h.queue.Enqueue(job); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "queue"})
		return
	}
	h.mu.Lock()
	h.status[code] = "queued"
	h.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]string{"url": statusURL, "confirmation_code": code})
}

func (h *DeletionHandler) get(w http.ResponseWriter, r *http.Request) {
	code := r.URL.Query().Get("code")
	if code == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "code"})
		return
	}
	h.mu.Lock()
	status, ok := h.status[code]
	h.mu.Unlock()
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
