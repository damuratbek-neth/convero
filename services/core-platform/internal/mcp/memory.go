package mcp

import (
	"context"
	"errors"
	"time"
)

type Token struct {
	Principal Principal
	ExpiresAt time.Time
	Revoked   bool
}

type MemoryTokens map[string]Token

func (m MemoryTokens) Principal(_ context.Context, raw string) (Principal, error) {
	token, ok := m[raw]
	if !ok || token.Revoked || !token.ExpiresAt.After(time.Now()) {
		return Principal{}, errors.New("token")
	}
	return token.Principal, nil
}
