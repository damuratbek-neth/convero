package meta

import (
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestDeletionPersistsInPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		dsn = "postgres://postgres:local-dev-only@127.0.0.1:5432/convero?sslmode=disable"
	}
	db, err := sql.Open("pgx", dsn)
	if err != nil {
		t.Skip(err)
	}
	defer func() { _ = db.Close() }()
	if err := db.PingContext(context.Background()); err != nil {
		t.Skip(err)
	}
	var table sql.NullString
	if err := db.QueryRowContext(context.Background(), "SELECT to_regclass('public.data_deletion_requests')").Scan(&table); err != nil || !table.Valid {
		t.Skip("data_deletion_requests is not migrated")
	}
	workspace := "cccccccc-cccc-cccc-cccc-cccccccccccc"
	_, _ = db.ExecContext(context.Background(), "DELETE FROM data_deletion_requests WHERE workspace_id = $1", workspace)
	_, err = db.ExecContext(context.Background(), `
		INSERT INTO workspaces (id, region_id, display_name)
		VALUES ($1, 'us-east', 'deletion')
		ON CONFLICT (id) DO NOTHING`, workspace)
	if err != nil {
		t.Fatal(err)
	}
	store := NewPostgresDeletionStore(db)
	row := DeletionRecord{
		ConfirmationCode: "code-pg-1",
		RegionID:         "us-east",
		WorkspaceID:      workspace,
		UserID:           "user-pg",
		Status:           "queued",
		ShredDEK:         true,
		PurgeVault:       true,
	}
	if err := store.Save(context.Background(), row); err != nil {
		t.Fatal(err)
	}
	status, ok, err := store.Status(context.Background(), workspace, row.ConfirmationCode)
	if err != nil || !ok || status != "queued" {
		t.Fatalf("status %q ok %v err %v", status, ok, err)
	}
	_, ok, err = store.Status(context.Background(), "dddddddd-dddd-dddd-dddd-dddddddddddd", row.ConfirmationCode)
	if err != nil {
		t.Fatal(err)
	}
	if ok {
		t.Fatal("cross-workspace status was visible")
	}
	_, err = db.ExecContext(context.Background(), `
		DO $$
		BEGIN
		  IF NOT EXISTS (SELECT 1 FROM pg_roles WHERE rolname = 'rls_login') THEN
		    CREATE ROLE rls_login LOGIN PASSWORD 'local-dev-only' NOSUPERUSER NOBYPASSRLS INHERIT;
		  END IF;
		END $$`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = db.ExecContext(context.Background(), "GRANT convero_app TO rls_login"); err != nil {
		t.Fatal(err)
	}
	restricted, err := sql.Open("pgx", "postgres://rls_login:local-dev-only@127.0.0.1:5432/convero?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = restricted.Close() }()
	count := func(workspaceID string) int {
		tx, err := restricted.BeginTx(context.Background(), nil)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = tx.Rollback() }()
		if _, err = tx.ExecContext(context.Background(), "SELECT set_config('app.workspace_id', $1, true)", workspaceID); err != nil {
			t.Fatal(err)
		}
		var n int
		if err = tx.QueryRowContext(context.Background(),
			"SELECT count(*) FROM data_deletion_requests WHERE confirmation_code = $1", row.ConfirmationCode).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	if count("dddddddd-dddd-dddd-dddd-dddddddddddd") != 0 {
		t.Fatal("rls exposed another workspace")
	}
	if count(workspace) != 1 {
		t.Fatal("rls hid the owning workspace")
	}
}
