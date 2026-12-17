package mcp

import (
	"context"
	"errors"
)

type MemoryTokens map[string]Principal

func (m MemoryTokens) Principal(_ context.Context, token string) (Principal, error) {
	principal, ok := m[token]
	if !ok {
		return Principal{}, errors.New("token")
	}
	return principal, nil
}
