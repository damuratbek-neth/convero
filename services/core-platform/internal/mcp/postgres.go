package mcp

import (
	"context"
	"database/sql"
)

type PostgresTokens struct {
	db *sql.DB
}

func NewPostgresTokens(db *sql.DB) *PostgresTokens {
	return &PostgresTokens{db: db}
}

func (s *PostgresTokens) Principal(ctx context.Context, token string) (Principal, error) {
	var principal Principal
	err := s.db.QueryRowContext(ctx,
		`SELECT workspace_id::text, region_id::text FROM app.mcp_workspace($1)`,
		HashToken(token),
	).Scan(&principal.WorkspaceID, &principal.RegionID)
	if err != nil {
		return Principal{}, err
	}
	return principal, nil
}
