package capi

import (
	"context"
	"database/sql"
	"os"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestRequireLedgerRejectsNil(t *testing.T) {
	if err := RequireLedger(context.Background(), nil); err == nil {
		t.Fatal("nil database was accepted")
	}
}

func TestLedgerRejectsSecondSendFromAFreshStore(t *testing.T) {
	admin := openLedgerDB(t)
	workspace := "11111111-1111-1111-1111-111111111111"
	_, err := admin.ExecContext(context.Background(), `
		INSERT INTO workspaces (id, region_id, display_name)
		VALUES ($1, 'us-east', 'capi-ledger')
		ON CONFLICT (id) DO NOTHING`, workspace)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = admin.ExecContext(context.Background(), "DELETE FROM capi_idempotency_ledger WHERE workspace_id = $1", workspace)
	ensureLedgerRole(t, admin)

	event := Event{
		WorkspaceID:   workspace,
		RegionID:      "us-east",
		DatasetID:     "ds-pg",
		EventID:       "evt-pg-1",
		EventName:     "Lead",
		Channel:       "messaging",
		PhoneNumberID: "1555",
		EventTime:     time.Now().UTC(),
	}
	sends := 0
	firstEngine := NewEngineWithLedger(NewPostgresLedger(openLedgerRLS(t)))
	firstEngine.ledger = NewPostgresLedger(openLedgerRLS(t))
	firstEngine.Sender = SenderFunc(func(context.Context, Event) error {
		sends++
		return nil
	})
	first, err := firstEngine.Dispatch(context.Background(), event)
	if err != nil || first.Disposition != "accepted" || sends != 1 {
		t.Fatalf("%+v sends %d err %v", first, sends, err)
	}

	fresh := NewEngineWithLedger(NewPostgresLedger(openLedgerRLS(t)))
	fresh.ledger = NewPostgresLedger(openLedgerRLS(t))
	fresh.Sender = SenderFunc(func(context.Context, Event) error {
		t.Fatal("second send left the process")
		return nil
	})
	second, err := fresh.Dispatch(context.Background(), event)
	if err != nil || second.Disposition != "duplicate" {
		t.Fatalf("%+v %v", second, err)
	}

	stale := event
	stale.EventID = "evt-pg-old"
	stale.EventName = "Purchase"
	stale.EventTime = time.Now().UTC().Add(-8 * 24 * time.Hour)
	staleEngine := NewEngineWithLedger(NewPostgresLedger(openLedgerRLS(t)))
	staleEngine.Now = func() time.Time { return time.Now().UTC() }
	staleEngine.Sender = SenderFunc(func(context.Context, Event) error {
		t.Fatal("stale purchase was sent")
		return nil
	})
	dropped, err := staleEngine.Dispatch(context.Background(), stale)
	if err != nil || dropped.Disposition != "dropped_stale" || dropped.EventName != "Purchase" || !dropped.EventTime.Equal(stale.EventTime) {
		t.Fatalf("freshness %+v %v", dropped, err)
	}
	again := NewEngineWithLedger(NewPostgresLedger(openLedgerRLS(t)))
	again.Sender = SenderFunc(func(context.Context, Event) error {
		t.Fatal("stale key was sent twice")
		return nil
	})
	dup, err := again.Dispatch(context.Background(), stale)
	if err != nil || dup.Disposition != "duplicate" {
		t.Fatalf("stale dup %+v %v", dup, err)
	}
}

func openLedgerDB(t *testing.T) *sql.DB {
	t.Helper()
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:local-dev-only@127.0.0.1:5432/convero?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err := db.PingContext(context.Background()); err != nil {
		t.Skip(err)
	}
	var table sql.NullString
	if err := db.QueryRowContext(context.Background(), "SELECT to_regclass('public.capi_idempotency_ledger')").Scan(&table); err != nil || !table.Valid {
		t.Skip("capi_idempotency_ledger is not migrated")
	}
	return db
}

func openLedgerRLS(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", "postgres://rls_login:local-dev-only@127.0.0.1:5432/convero?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func ensureLedgerRole(t *testing.T, admin *sql.DB) {
	t.Helper()
	_, err := admin.ExecContext(context.Background(), `
		DO $$
		BEGIN
		  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rls_login') THEN
		    CREATE ROLE rls_login LOGIN PASSWORD 'local-dev-only' NOSUPERUSER NOBYPASSRLS INHERIT;
		  END IF;
		END $$`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = admin.ExecContext(context.Background(), "GRANT convero_app TO rls_login"); err != nil {
		t.Fatal(err)
	}
}
