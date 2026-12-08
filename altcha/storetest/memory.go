package storetest

import (
	"context"
	"sync"
	"time"

	"github.com/meysam81/x/altcha"
)

type memory struct {
	mu    sync.Mutex
	spent map[string]time.Time
}

// NewMemory returns an in-memory altcha.ReplayStore that is safe for
// concurrent use. It is the reference implementation of the contract.
func NewMemory() altcha.ReplayStore {
	return &memory{spent: map[string]time.Time{}}
}

func (m *memory) MarkUsed(_ context.Context, signature string, expiresAt time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := time.Now()
	for sig, exp := range m.spent {
		if exp.Before(now) {
			delete(m.spent, sig)
		}
	}
	if _, ok := m.spent[signature]; ok {
		return false, nil
	}
	m.spent[signature] = expiresAt
	return true, nil
}
