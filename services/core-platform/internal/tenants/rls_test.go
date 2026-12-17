package tenants

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestProductTablesForceRLS(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:local-dev-only@127.0.0.1:5432/convero?sslmode=disable"
	}
	admin, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { _ = admin.Close() })
	if err = admin.PingContext(context.Background()); err != nil {
		t.Skip(err)
	}
	var column sql.NullString
	err = admin.QueryRowContext(context.Background(), `
		SELECT column_name FROM information_schema.columns
		WHERE table_name = 'mcp_oauth_clients' AND column_name = 'expires_at'`).Scan(&column)
	if err != nil || !column.Valid {
		t.Skip("mcp_oauth_clients.expires_at is not migrated")
	}
	if _, err = admin.ExecContext(context.Background(), `
		DO $$ BEGIN
		  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rls_login') THEN
		    CREATE ROLE rls_login LOGIN PASSWORD 'local-dev-only' NOSUPERUSER NOBYPASSRLS INHERIT;
		  END IF;
		END $$`); err != nil {
		t.Fatal(err)
	}
	if _, err = admin.ExecContext(context.Background(), "GRANT convero_app TO rls_login"); err != nil {
		t.Fatal(err)
	}
	var super, bypass bool
	if err = admin.QueryRowContext(context.Background(), `
		SELECT rolsuper, rolbypassrls FROM pg_roles WHERE rolname = 'rls_login'`).Scan(&super, &bypass); err != nil {
		t.Fatal(err)
	}
	if super || bypass {
		t.Fatal("rls_login bypasses row security")
	}
	north := "88888888-8888-8888-8888-888888888888"
	south := "99999999-9999-9999-9999-999999999999"
	cleanup(t, admin, north, south)
	t.Cleanup(func() { cleanup(t, admin, north, south) })
	for _, item := range []struct{ id, name string }{{north, "north"}, {south, "south"}} {
		if _, err = admin.ExecContext(context.Background(), `
			INSERT INTO workspaces (id, region_id, display_name) VALUES ($1, 'us-east', $2)`, item.id, item.name); err != nil {
			t.Fatal(err)
		}
	}
	seed(t, admin, north, "north")
	seed(t, admin, south, "south")
	login, err := sql.Open("pgx", "postgres://rls_login:local-dev-only@127.0.0.1:5432/convero?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = login.Close() })
	for _, table := range []string{"auth_sessions", "paddle_webhook_events", "custom_domains", "mcp_oauth_clients"} {
		if countRows(t, login, north, table, north) < 1 {
			t.Fatalf("%s own row", table)
		}
		if countRows(t, login, north, table, south) != 0 {
			t.Fatalf("%s leaked", table)
		}
	}
	var found int
	if err = admin.QueryRowContext(context.Background(), `SELECT count(*) FROM app.mcp_workspace('hash-north')`).Scan(&found); err != nil {
		t.Fatal(err)
	}
	if found != 1 {
		t.Fatal(found)
	}
	if err = admin.QueryRowContext(context.Background(), `SELECT count(*) FROM app.mcp_workspace('hash-expired')`).Scan(&found); err != nil {
		t.Fatal(err)
	}
	if found != 0 {
		t.Fatal("expired token")
	}
	if err = admin.QueryRowContext(context.Background(), `SELECT count(*) FROM app.mcp_workspace('hash-revoked')`).Scan(&found); err != nil {
		t.Fatal(err)
	}
	if found != 0 {
		t.Fatal("revoked token")
	}
}

func seed(t *testing.T, db *sql.DB, workspace, name string) {
	t.Helper()
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, `
		INSERT INTO auth_sessions (workspace_id, region_id, subject, provider, expires_at)
		VALUES ($1, 'us-east', $2, 'oidc', now() + interval '1 day')`, workspace, name); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO paddle_webhook_events (event_id, workspace_id, region_id, event_type)
		VALUES ($2, $1, 'us-east', 'subscription.created')`, workspace, "evt-"+name); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO custom_domains (workspace_id, region_id, hostname, cname_target, saas_state)
		VALUES ($1, 'us-east', $2, 't.convero.example', 'pending')`, workspace, name+".example"); err != nil {
		t.Fatal(err)
	}
	if _, err := db.ExecContext(ctx, `
		INSERT INTO mcp_oauth_clients (client_id, workspace_id, region_id, token_hash, scopes, expires_at)
		VALUES ($2, $1, 'us-east', $3, 'read', now() + interval '1 day')`, workspace, "client-"+name, "hash-"+name); err != nil {
		t.Fatal(err)
	}
	if name == "north" {
		if _, err := db.ExecContext(ctx, `
			INSERT INTO mcp_oauth_clients (client_id, workspace_id, region_id, token_hash, scopes, expires_at)
			VALUES ('client-expired', $1, 'us-east', 'hash-expired', 'read', now() - interval '1 day')`, workspace); err != nil {
			t.Fatal(err)
		}
		if _, err := db.ExecContext(ctx, `
			INSERT INTO mcp_oauth_clients (client_id, workspace_id, region_id, token_hash, scopes, expires_at, revoked_at)
			VALUES ('client-revoked', $1, 'us-east', 'hash-revoked', 'read', now() + interval '1 day', now())`, workspace); err != nil {
			t.Fatal(err)
		}
	}
}

func countRows(t *testing.T, db *sql.DB, guc, table, workspace string) int {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(context.Background(), "SELECT set_config('app.workspace_id', $1, true)", guc); err != nil {
		t.Fatal(err)
	}
	var n int
	if err = tx.QueryRowContext(context.Background(), countSQL(table), workspace).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func countSQL(table string) string {
	switch table {
	case "auth_sessions":
		return "SELECT count(*) FROM auth_sessions WHERE workspace_id = $1"
	case "paddle_webhook_events":
		return "SELECT count(*) FROM paddle_webhook_events WHERE workspace_id = $1"
	case "custom_domains":
		return "SELECT count(*) FROM custom_domains WHERE workspace_id = $1"
	case "mcp_oauth_clients":
		return "SELECT count(*) FROM mcp_oauth_clients WHERE workspace_id = $1"
	default:
		return "SELECT 0"
	}
}

func cleanup(t *testing.T, db *sql.DB, ids ...string) {
	t.Helper()
	for _, id := range ids {
		for _, statement := range []string{
			"DELETE FROM mcp_oauth_clients WHERE workspace_id = $1",
			"DELETE FROM custom_domains WHERE workspace_id = $1",
			"DELETE FROM paddle_webhook_events WHERE workspace_id = $1",
			"DELETE FROM auth_sessions WHERE workspace_id = $1",
			"DELETE FROM workspaces WHERE id = $1",
		} {
			if _, err := db.ExecContext(context.Background(), statement, id); err != nil {
				t.Fatal(err)
			}
		}
	}
}
