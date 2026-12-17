package billing

import (
	"context"
	"sync"
)

type Memory struct {
	mu   sync.Mutex
	seen map[string]struct{}
	subs map[string]Subscription
}

func NewMemory() *Memory {
	return &Memory{seen: map[string]struct{}{}, subs: map[string]Subscription{}}
}

func (m *Memory) Load(_ context.Context, providerID string) (Subscription, bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	sub, ok := m.subs[providerID]
	return sub, ok, nil
}

func (m *Memory) Apply(_ context.Context, eventID, _ string, sub Subscription) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.seen[eventID]; ok {
		return true, nil
	}
	m.seen[eventID] = struct{}{}
	m.subs[sub.ProviderID] = sub
	return false, nil
}
