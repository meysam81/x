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
// concurrent use. It is the reference implementation of the contract, for
// tests and low volume only: MarkUsed sweeps every entry under one mutex on
// each call (O(n) in the spends within TTL plus a minute), the package imports
// testing, and the store forgets on restart. A restarted process with a fixed
// HMACKey therefore accepts each pre-restart solution once more until it
// expires; pair it with RandomKey or use a durable store. Production wants an
// indexed store: INSERT ... ON CONFLICT DO NOTHING on the signature with an
// expiry column, or Redis SET NX with an expiry.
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
