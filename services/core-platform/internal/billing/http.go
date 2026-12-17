package billing

import (
	"encoding/json"
	"io"
	"net/http"
)

func Register(mux *http.ServeMux, store Store, secret string) {
	mux.HandleFunc("POST /billing/paddle", func(w http.ResponseWriter, r *http.Request) {
		if secret == "" {
			http.Error(w, "paddle", http.StatusServiceUnavailable)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			http.Error(w, "body", http.StatusBadRequest)
			return
		}
		if !VerifyPaddle([]byte(secret), r.Header.Get("Paddle-Signature"), body) {
			http.Error(w, "signature", http.StatusUnauthorized)
			return
		}
		result, err := Reconcile(r.Context(), store, body)
		if err != nil {
			http.Error(w, "event", http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(result)
	})
	mux.HandleFunc("GET /billing/quota", func(w http.ResponseWriter, r *http.Request) {
		sub, ok, err := store.Quota(r.Context(), r.URL.Query().Get("workspace_id"))
		if err != nil {
			http.Error(w, "quota", http.StatusInternalServerError)
			return
		}
		if !ok {
			http.Error(w, "quota", http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(sub)
	})
}
