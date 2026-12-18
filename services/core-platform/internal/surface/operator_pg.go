package surface

import (
	"context"
	"database/sql"
	"strings"
	"time"
)

const (
	operatorFindSQL = `
		SELECT workspace_id::text, display_name, region_id::text, tier_cents, number_status, deletion_status
		FROM app.operator_workspace($1::uuid)`
	operatorAuditSQL = `
		INSERT INTO audit_logs (workspace_id, region_id, actor, action, object_key)
		VALUES ($1::uuid, $2::region_id, $3, 'break_glass', $4)`
	operatorGlassSQL = `
		INSERT INTO break_glass (workspace_id, region_id, actor, reason, until_at)
		VALUES ($1::uuid, $2::region_id, $3, $4, $5)`
	operatorOpenSQL = `
		SELECT 1
		FROM break_glass
		WHERE workspace_id = $1::uuid
		  AND actor = $2
		  AND until_at > $3
		  AND length(btrim(reason)) > 0`
)

type PostgresOperator struct {
	db *sql.DB
}

func NewPostgresOperator(db *sql.DB) OperatorStore {
	return &PostgresOperator{db: db}
}

func (s *PostgresOperator) Find(id string) (OperatorRecord, bool) {
	var row OperatorRecord
	err := s.db.QueryRowContext(context.Background(), operatorFindSQL, id).Scan(
		&row.WorkspaceID, &row.Name, &row.RegionID, &row.TierCents, &row.NumberStatus, &row.DeletionStatus,
	)
	if err != nil {
		return OperatorRecord{}, false
	}
	return row, true
}

func (s *PostgresOperator) RecordBreakGlass(row BreakGlass) error {
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	var region string
	err = tx.QueryRowContext(context.Background(), `
		SELECT region_id::text FROM app.operator_workspace($1::uuid)`, row.WorkspaceID).Scan(&region)
	if err != nil {
		return err
	}
	if _, err = tx.ExecContext(context.Background(), `SELECT set_config('app.workspace_id', $1, true)`, row.WorkspaceID); err != nil {
		return err
	}
	if _, err = tx.ExecContext(context.Background(), operatorAuditSQL, row.WorkspaceID, region, row.Actor, row.Reason); err != nil {
		return err
	}
	if _, err = tx.ExecContext(context.Background(), operatorGlassSQL, row.WorkspaceID, region, row.Actor, row.Reason, row.Until); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *PostgresOperator) Open(actor, workspaceID string, now time.Time) (string, bool) {
	tx, err := s.db.BeginTx(context.Background(), nil)
	if err != nil {
		return "", false
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(context.Background(), `SELECT set_config('app.workspace_id', $1, true)`, workspaceID); err != nil {
		return "", false
	}
	var one int
	err = tx.QueryRowContext(context.Background(), operatorOpenSQL, workspaceID, actor, now.UTC()).Scan(&one)
	if err != nil {
		return "", false
	}
	return "granted", true
}

func operatorSQLReadsVault() bool {
	joined := strings.ToLower(operatorFindSQL + operatorAuditSQL + operatorGlassSQL + operatorOpenSQL)
	return strings.Contains(joined, "pii_vault") || strings.Contains(joined, "phone") || strings.Contains(joined, "email")
}
