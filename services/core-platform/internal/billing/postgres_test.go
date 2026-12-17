package billing

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestPostgresReconcileIsIdempotent(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:local-dev-only@127.0.0.1:5432/convero?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	if err = db.PingContext(context.Background()); err != nil {
		t.Skip(err)
	}
	var table sql.NullString
	if err = db.QueryRowContext(context.Background(), "SELECT to_regclass('public.paddle_webhook_events')").Scan(&table); err != nil || !table.Valid {
		t.Skip("paddle_webhook_events is not migrated")
	}
	workspace := "44444444-4444-4444-4444-444444444444"
	_, _ = db.ExecContext(context.Background(), "DELETE FROM paddle_webhook_events WHERE workspace_id = $1", workspace)
	_, _ = db.ExecContext(context.Background(), "DELETE FROM paddle_subscriptions WHERE workspace_id = $1", workspace)
	_, err = db.ExecContext(context.Background(), `
		INSERT INTO workspaces (id, region_id, display_name)
		VALUES ($1, 'us-east', 'paddle')
		ON CONFLICT (id) DO NOTHING`, workspace)
	if err != nil {
		t.Fatal(err)
	}
	store := NewPostgresStore(db)
	body := eventJSON("evt-pg-1", "subscription.created", "sub_pg_1", workspace, "34900", "active")
	first, err := Reconcile(context.Background(), store, body)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Reconcile(context.Background(), store, body)
	if err != nil {
		t.Fatal(err)
	}
	if first.Duplicate || !second.Duplicate || second.WorkspaceQuota != 25 || second.ConversationQuota != 100000 {
		t.Fatalf("%+v %+v", first, second)
	}
	var quota int
	if err = db.QueryRowContext(context.Background(),
		"SELECT conversation_quota FROM paddle_subscriptions WHERE provider_id = 'sub_pg_1'").Scan(&quota); err != nil {
		t.Fatal(err)
	}
	if quota != 100000 {
		t.Fatal(quota)
	}
}
