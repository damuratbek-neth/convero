package meta

import (
	"bytes"
	"context"
	"database/sql"
	"os"
	"testing"

	_ "github.com/jackc/pgx/v5/stdlib"
)

func TestVaultCiphertextIsHiddenFromAnotherWorkspace(t *testing.T) {
	admin := openPostgres(t)
	ownerID := "22222222-2222-2222-2222-222222222222"
	otherID := "33333333-3333-3333-3333-333333333333"
	_, err := admin.ExecContext(context.Background(), `
		INSERT INTO workspaces (id, region_id, display_name)
		VALUES ($1, 'us-east', 'vault-owner'), ($2, 'us-east', 'vault-other')
		ON CONFLICT (id) DO NOTHING`, ownerID, otherID)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = admin.ExecContext(context.Background(), "DELETE FROM pii_vault WHERE workspace_id = $1", ownerID)
	ensureRLSLogin(t, admin)

	kek := bytes32()
	rec, err := SealToken(kek, []byte("tenant-token"), "us-east", "phone-pg")
	if err != nil {
		t.Fatal(err)
	}
	owner := openRLS(t)
	vault := NewPostgresVault(owner)
	if err := vault.Put(context.Background(), ownerID, rec); err != nil {
		t.Fatal(err)
	}

	other := NewPostgresVault(openRLS(t))
	if _, err := other.Read(context.Background(), otherID, rec.ObjectKey); err == nil {
		t.Fatal("second workspace read the ciphertext row")
	}
	var visible int
	if err := countVault(t, openRLS(t), otherID, rec.ObjectKey, &visible); err != nil {
		t.Fatal(err)
	}
	if visible != 0 {
		t.Fatal("rls exposed another workspace")
	}

	fresh := NewPostgresVault(openRLS(t))
	got, err := fresh.Read(context.Background(), ownerID, rec.ObjectKey)
	if err != nil {
		t.Fatal(err)
	}
	if string(got.Ciphertext) == "tenant-token" || got.RegionID != "us-east" || got.SHA256Hex != rec.SHA256Hex {
		t.Fatalf("row %+v", got)
	}
	if !bytes.Equal(got.Ciphertext, rec.Ciphertext) {
		t.Fatal("ciphertext bytes changed")
	}
	if len(got.Ciphertext) < 12+16 || !bytes.Equal(got.Ciphertext[:12], rec.Ciphertext[:12]) || !bytes.Equal(got.Ciphertext[len(got.Ciphertext)-16:], rec.Ciphertext[len(rec.Ciphertext)-16:]) {
		t.Fatal("nonce or auth tag was not stored")
	}
	opened, err := OpenToken(kek, got)
	if err != nil || string(opened) != "tenant-token" {
		t.Fatalf("open %q %v", opened, err)
	}
	if err := countVault(t, openRLS(t), ownerID, rec.ObjectKey, &visible); err != nil || visible != 1 {
		t.Fatalf("owner count %d err %v", visible, err)
	}
}

func openPostgres(t *testing.T) *sql.DB {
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
	if err := db.QueryRowContext(context.Background(), "SELECT to_regclass('public.pii_vault')").Scan(&table); err != nil || !table.Valid {
		t.Skip("pii_vault is not migrated")
	}
	var column sql.NullString
	err = db.QueryRowContext(context.Background(), `
		SELECT column_name FROM information_schema.columns
		WHERE table_name = 'pii_vault' AND column_name = 'ciphertext'`).Scan(&column)
	if err != nil || !column.Valid {
		t.Skip("pii_vault.ciphertext is not migrated")
	}
	return db
}

func openRLS(t *testing.T) *sql.DB {
	t.Helper()
	db, err := sql.Open("pgx", "postgres://rls_login:local-dev-only@127.0.0.1:5432/convero?sslmode=disable")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = db.Close() })
	return db
}

func ensureRLSLogin(t *testing.T, admin *sql.DB) {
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

func countVault(t *testing.T, db *sql.DB, workspaceID, objectKey string, n *int) error {
	t.Helper()
	tx, err := db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(context.Background(), "SELECT set_config('app.workspace_id', $1, true)", workspaceID); err != nil {
		return err
	}
	return tx.QueryRowContext(context.Background(),
		"SELECT count(*) FROM pii_vault WHERE object_key = $1", objectKey).Scan(n)
}
