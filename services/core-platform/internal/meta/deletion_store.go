package meta

import (
	"context"
	"database/sql"
	"strings"
	"sync"
)

type MemoryDeletionStore struct {
	mu   sync.Mutex
	rows []DeletionRecord
}

func NewMemoryDeletionStore() *MemoryDeletionStore {
	return &MemoryDeletionStore{}
}

func (s *MemoryDeletionStore) Save(_ context.Context, row DeletionRecord) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.rows = append(s.rows, row)
	return nil
}

func (s *MemoryDeletionStore) Status(_ context.Context, workspaceID, code string) (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, row := range s.rows {
		if row.ConfirmationCode == code && (workspaceID == "" || row.WorkspaceID == workspaceID) {
			return row.Status, true, nil
		}
	}
	return "", false, nil
}

func (s *MemoryDeletionStore) Records() []DeletionRecord {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]DeletionRecord, len(s.rows))
	copy(out, s.rows)
	return out
}

type PostgresDeletionStore struct {
	db *sql.DB
}

func NewPostgresDeletionStore(db *sql.DB) *PostgresDeletionStore {
	return &PostgresDeletionStore{db: db}
}

func (s *PostgresDeletionStore) Save(ctx context.Context, row DeletionRecord) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", row.WorkspaceID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO data_deletion_requests (
			confirmation_code, workspace_id, region_id, user_id, status, shred_dek, purge_vault
		) VALUES ($1, $2, $3, $4, $5, $6, $7)`,
		row.ConfirmationCode, row.WorkspaceID, row.RegionID, row.UserID, row.Status, row.ShredDEK, row.PurgeVault,
	)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresDeletionStore) Status(ctx context.Context, workspaceID, code string) (string, bool, error) {
	if strings.TrimSpace(workspaceID) == "" {
		var status sql.NullString
		err := s.db.QueryRowContext(ctx, `SELECT app.deletion_status($1)`, code).Scan(&status)
		if err != nil {
			return "", false, err
		}
		if !status.Valid || status.String == "" {
			return "", false, nil
		}
		return status.String, true, nil
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", workspaceID); err != nil {
		return "", false, err
	}
	var status string
	err = tx.QueryRowContext(ctx, `
		SELECT status FROM data_deletion_requests
		WHERE confirmation_code = $1 AND workspace_id = $2`, code, workspaceID).Scan(&status)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return status, true, nil
}
