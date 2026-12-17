package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"log"
	"net/http"
	"os"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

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
	meta.NewDeletionHandler(
		[]byte(os.Getenv("META_APP_SECRET")),
		meta.AppDomain(),
		envOr("REGION_ID", "us-east"),
		os.Getenv("DELETION_WORKSPACE_ID"),
		deletionStore(),
	).Register(mux)
	meta.MaybeStart(context.Background())
	server := &http.Server{
		Addr:              ":8082",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func deletionStore() meta.DeletionStore {
	dsn := os.Getenv("DATABASE_URL")
	if dsn == "" {
		log.Print("DATABASE_URL is empty; data deletion status stays in process memory")
		return meta.NewMemoryDeletionStore()
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		log.Fatalf("deletion store: %v", err)
	}
	return meta.NewPostgresDeletionStore(db)
}
