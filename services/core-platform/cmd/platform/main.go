package main

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	"convero.example/core-platform/internal/meta"
	"convero.example/core-platform/internal/workflows"
)

func main() {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":    "ok",
			"service":   "core-platform",
			"workflows": workflows.Names(),
		})
	})
	meta.NewDeletionHandler([]byte(os.Getenv("META_APP_SECRET")), meta.AppDomain(), meta.NewMemoryQueue()).Register(mux)
	meta.MaybeStart(context.Background())
	server := &http.Server{
		Addr:              ":8082",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}
