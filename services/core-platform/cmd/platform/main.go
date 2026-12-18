package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"os"
	"strings"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"convero.example/core-platform/internal/billing"
	"convero.example/core-platform/internal/capi"
	"convero.example/core-platform/internal/mcp"
	"convero.example/core-platform/internal/meta"
	"convero.example/core-platform/internal/prodguard"
	"convero.example/core-platform/internal/surface"
	"convero.example/core-platform/internal/tenants"
	"convero.example/core-platform/internal/workflows"
)

func main() {
	if message := prodguard.Block(); message != "" {
		log.Fatal(message)
	}
	if message := prodguard.BlockAdapters(); message != "" {
		log.Fatal(message)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{
			"status":    "ok",
			"service":   "core-platform",
			"workflows": workflows.Names(),
		})
	})
	db, err := openProductionDB(os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	if err = capi.RequireLedger(context.Background(), db); err != nil {
		log.Fatal(err)
	}
	capi.ConfigureLedger(capi.NewPostgresLedger(db))
	store := billing.NewPostgresStore(db)
	billing.Register(mux, store, os.Getenv("PADDLE_WEBHOOK_SECRET"))
	clickHouse := liveClickHouse()
	region := envOr("REGION_ID", "us-east")
	mcp.Register(mux, mcp.NewPostgresTokens(db), mcp.NewClickHouse(clickHouse, region))
	temporalClient := startTemporal(db, clickHouse)
	surface.Register(mux, surface.Deps{
		ClickHouse: clickHouse,
		Signal:     signalWorkflow(temporalClient),
		Queue:      queueItems(db),
	})
	startConsumer(db, clickHouse, temporalClient)
	surface.RegisterOperator(mux, surface.NewPostgresOperator(db), operatorActors(os.Getenv("OPERATOR_ACTORS")))
	tenants.RegisterMembership(mux, tenants.NewPostgresMembership(db))
	meta.NewDeletionHandler(
		[]byte(os.Getenv("META_APP_SECRET")),
		meta.AppDomain(),
		envOr("REGION_ID", "us-east"),
		os.Getenv("DELETION_WORKSPACE_ID"),
		deletionStore(db),
	).Register(mux)
	meta.MaybeStart(context.Background())
	server := &http.Server{
		Addr:              ":8082",
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Fatal(server.ListenAndServe())
}

func operatorActors(raw string) map[string]struct{} {
	actors := map[string]struct{}{}
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part != "" {
			actors[part] = struct{}{}
		}
	}
	return actors
}

func envOr(name, fallback string) string {
	if value := os.Getenv(name); value != "" {
		return value
	}
	return fallback
}

func openProductionDB(dsn string) (*sql.DB, error) {
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("capi_idempotency_ledger is not configured")
	}
	return sql.Open("pgx", dsn)
}

func deletionStore(db *sql.DB) meta.DeletionStore {
	if db == nil {
		return meta.NewMemoryDeletionStore()
	}
	return meta.NewPostgresDeletionStore(db)
}
