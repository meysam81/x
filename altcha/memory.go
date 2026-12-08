package altcha

import (
	"container/heap"
	"context"
	"errors"
	"sync"
	"time"
)

// DefaultMaxEntries is the number of spent challenges a MemoryStore holds
// before it refuses new spends. At about 200 bytes an entry that is some 20 MB,
// and it covers 150 spends a second sustained for a full DefaultTTL plus the
// replay grace.
const DefaultMaxEntries = 100_000

// ErrStoreFull means the replay store is at its bound and cannot record
// another spend. The challenge is not spent and the payload stays valid until
// it expires, so callers answer "unavailable, try again" (HTTP 503), never
// "invalid" or "already used". It matches neither ErrInvalid nor ErrReplayed.
var ErrStoreFull = errors.New("altcha: replay store full")

// MemoryStore is an in-memory ReplayStore for production use in a single
// process. It is safe for concurrent use.
//
// It holds at most DefaultMaxEntries spends, each until its expiry, and sweeps
// expired ones on every call, in O(log n) amortised. At the bound a new
// signature is refused with ErrStoreFull: the store fails closed and never
// evicts, because evicting a live spend would let that proof through a second
// time. A replay of a held signature still reports not fresh when the store is
// full.
//
// Entries age on the clock of the Service the store is given to New, so one
// MemoryStore serves one Service; used on its own it follows time.Now. The
// store's expiry follows that clock: if it steps back after a spent signature
// was swept, the signature verifies as fresh again, so a caller that injects a
// clock must keep it monotonic. The store forgets everything on restart, so pair it with a per-process
// RandomKey. It knows nothing of other processes: with more than one replica
// use a shared store.
type MemoryStore struct {
	mu    sync.Mutex
	max   int
	now   func() time.Time
	spent map[string]struct{}
	byExp expiryHeap
}

// NewMemoryStore returns an empty MemoryStore bounded at DefaultMaxEntries.
func NewMemoryStore() *MemoryStore {
	return &MemoryStore{
		max:   DefaultMaxEntries,
		now:   time.Now,
		spent: map[string]struct{}{},
	}
}

// setClock is called by New with the Service's clock.
func (m *MemoryStore) setClock(now func() time.Time) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.now = now
}

// Len returns the number of entries held, swept or not.
func (m *MemoryStore) Len() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return len(m.spent)
}

// MarkUsed implements ReplayStore. It returns ErrStoreFull, with fresh false
// and nothing stored, when signature is new and the store is at its bound.
func (m *MemoryStore) MarkUsed(_ context.Context, signature string, expiresAt time.Time) (bool, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	now := m.now()
	for len(m.byExp) > 0 && !m.byExp[0].expiresAt.After(now) {
		delete(m.spent, heap.Pop(&m.byExp).(spend).signature)
	}
	if _, ok := m.spent[signature]; ok {
		return false, nil
	}
	if !expiresAt.After(now) {
		return true, nil
	}
	if len(m.spent) >= m.max {
		return false, ErrStoreFull
	}
	m.spent[signature] = struct{}{}
	heap.Push(&m.byExp, spend{signature: signature, expiresAt: expiresAt})
	return true, nil
}

type spend struct {
	signature string
	expiresAt time.Time
}

// expiryHeap is a min-heap on expiry.
type expiryHeap []spend

func (h expiryHeap) Len() int           { return len(h) }
func (h expiryHeap) Less(i, j int) bool { return h[i].expiresAt.Before(h[j].expiresAt) }
func (h expiryHeap) Swap(i, j int)      { h[i], h[j] = h[j], h[i] }
func (h *expiryHeap) Push(x any)        { *h = append(*h, x.(spend)) }
func (h *expiryHeap) Pop() any {
	old := *h
	n := len(old)
	x := old[n-1]
	old[n-1] = spend{}
	*h = old[:n-1]
	return x
}
