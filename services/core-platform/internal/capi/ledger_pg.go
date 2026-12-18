package capi

import (
	"context"
	"database/sql"
	"errors"
	"time"
)

type PostgresLedger struct {
	db *sql.DB
}

func NewPostgresLedger(db *sql.DB) *PostgresLedger {
	return &PostgresLedger{db: db}
}

func RequireLedger(ctx context.Context, db *sql.DB) error {
	if db == nil {
		return errors.New("capi_idempotency_ledger is not configured")
	}
	var name sql.NullString
	if err := db.QueryRowContext(ctx, "SELECT to_regclass('public.capi_idempotency_ledger')").Scan(&name); err != nil {
		return err
	}
	if !name.Valid || name.String == "" {
		return errors.New("capi_idempotency_ledger is not configured")
	}
	return nil
}

func (s *PostgresLedger) Get(ctx context.Context, event Event) (string, bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return "", false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", event.WorkspaceID); err != nil {
		return "", false, err
	}
	var disposition string
	err = tx.QueryRowContext(ctx, `
		SELECT disposition FROM capi_idempotency_ledger
		WHERE workspace_id = $1 AND channel = $2 AND dataset_id = $3 AND event_id = $4`,
		event.WorkspaceID, event.Channel, event.DatasetID, event.EventID).Scan(&disposition)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return disposition, true, nil
}

func (s *PostgresLedger) Commit(ctx context.Context, event Event, disposition string) error {
	when := event.EventTime
	if when.IsZero() {
		when = time.Now().UTC()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", event.WorkspaceID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO capi_idempotency_ledger (
			workspace_id, region_id, dataset_id, event_id, channel, phone_number_id, disposition, event_time
		) VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
		ON CONFLICT (workspace_id, channel, dataset_id, event_id) DO NOTHING`,
		event.WorkspaceID, event.RegionID, event.DatasetID, event.EventID, event.Channel, event.PhoneNumberID, disposition, when,
	)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrExists
	}
	return tx.Commit()
}

func (s *PostgresLedger) Reserve(ctx context.Context, event Event) error {
	return s.Commit(ctx, event, "reserved")
}

func (s *PostgresLedger) Finish(ctx context.Context, event Event, disposition string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", event.WorkspaceID); err != nil {
		return err
	}
	result, err := tx.ExecContext(ctx, `
		UPDATE capi_idempotency_ledger
		SET disposition = $5
		WHERE workspace_id = $1 AND channel = $2 AND dataset_id = $3 AND event_id = $4 AND disposition = 'reserved'`,
		event.WorkspaceID, event.Channel, event.DatasetID, event.EventID, disposition,
	)
	if err != nil {
		return err
	}
	n, err := result.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrExists
	}
	return tx.Commit()
}
