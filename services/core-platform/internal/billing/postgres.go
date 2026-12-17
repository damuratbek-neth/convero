package billing

import (
	"context"
	"database/sql"
	"errors"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

func (s *PostgresStore) Load(ctx context.Context, providerID string) (Subscription, bool, error) {
	var sub Subscription
	err := s.db.QueryRowContext(ctx, `
		SELECT workspace_id::text, region_id::text, provider_id, tier_cents, status,
		       workspace_quota, conversation_quota
		FROM paddle_subscriptions
		WHERE provider_id = $1`, providerID).Scan(
		&sub.WorkspaceID, &sub.RegionID, &sub.ProviderID, &sub.TierCents, &sub.Status,
		&sub.WorkspaceQuota, &sub.ConversationQuota,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Subscription{}, false, nil
	}
	if err != nil {
		return Subscription{}, false, err
	}
	return sub, true, nil
}

func (s *PostgresStore) Quota(ctx context.Context, workspaceID string) (Subscription, bool, error) {
	var sub Subscription
	err := s.db.QueryRowContext(ctx, `
		SELECT workspace_id::text, region_id::text, provider_id, tier_cents, status,
		       workspace_quota, conversation_quota
		FROM paddle_subscriptions
		WHERE workspace_id = $1
		ORDER BY tier_cents DESC
		LIMIT 1`, workspaceID).Scan(
		&sub.WorkspaceID, &sub.RegionID, &sub.ProviderID, &sub.TierCents, &sub.Status,
		&sub.WorkspaceQuota, &sub.ConversationQuota,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return Subscription{}, false, nil
	}
	if err != nil {
		return Subscription{}, false, err
	}
	return sub, true, nil
}

func (s *PostgresStore) Apply(ctx context.Context, eventID, eventType string, sub Subscription) (bool, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return false, err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err = tx.ExecContext(ctx, "SELECT set_config('app.workspace_id', $1, true)", sub.WorkspaceID); err != nil {
		return false, err
	}
	result, err := tx.ExecContext(ctx, `
		INSERT INTO paddle_webhook_events (event_id, workspace_id, region_id, event_type)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (event_id) DO NOTHING`, eventID, sub.WorkspaceID, sub.RegionID, eventType)
	if err != nil {
		return false, err
	}
	rows, err := result.RowsAffected()
	if err != nil {
		return false, err
	}
	if rows == 0 {
		return true, tx.Commit()
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO paddle_subscriptions (
		  workspace_id, region_id, provider, tier_cents, currency, meta_fee_markup_bps, status,
		  provider_id, workspace_quota, conversation_quota
		) VALUES ($1, $2, 'paddle', $3, 'USD', 0, $4, $5, $6, $7)
		ON CONFLICT (provider_id) DO UPDATE SET
		  tier_cents = EXCLUDED.tier_cents,
		  status = EXCLUDED.status,
		  workspace_quota = EXCLUDED.workspace_quota,
		  conversation_quota = EXCLUDED.conversation_quota`,
		sub.WorkspaceID, sub.RegionID, sub.TierCents, sub.Status, sub.ProviderID,
		sub.WorkspaceQuota, sub.ConversationQuota,
	)
	if err != nil {
		return false, err
	}
	return false, tx.Commit()
}
