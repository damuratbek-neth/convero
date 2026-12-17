package meta

import (
	"context"
	"database/sql"
	"errors"
)

type PostgresVault struct {
	db *sql.DB
}

func NewPostgresVault(db *sql.DB) *PostgresVault {
	return &PostgresVault{db: db}
}

func (s *PostgresVault) Put(ctx context.Context, workspaceID string, rec VaultRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", workspaceID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO pii_vault (
			workspace_id, region_id, kms_key_id, dek_wrapped, ciphertext, algorithm, object_key, sha256_hex
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)`,
		workspaceID, rec.RegionID, rec.KMSKeyID, rec.DEKWrapped, rec.Ciphertext, rec.Algorithm, rec.ObjectKey, rec.SHA256Hex,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresVault) Read(ctx context.Context, callerWorkspace, objectKey string) (VaultRecord, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return VaultRecord{}, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", callerWorkspace); err != nil {
		return VaultRecord{}, err
	}
	var rec VaultRecord
	err = tx.QueryRowContext(ctx, `
		SELECT kms_key_id, dek_wrapped, ciphertext, algorithm, object_key, sha256_hex, region_id
		FROM pii_vault
		WHERE object_key = $1`, objectKey).Scan(
		&rec.KMSKeyID, &rec.DEKWrapped, &rec.Ciphertext, &rec.Algorithm, &rec.ObjectKey, &rec.SHA256Hex, &rec.RegionID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return VaultRecord{}, errors.New("rls")
	}
	if err != nil {
		return VaultRecord{}, err
	}
	return rec, nil
}
