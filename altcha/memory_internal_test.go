package altcha

import (
	"errors"
	"testing"
	"time"
)

type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

func newTestStore(max int) (*MemoryStore, *fakeClock) {
	c := &fakeClock{t: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)}
	m := NewMemoryStore()
	m.max = max
	m.setClock(c.now)
	return m, c
}

func mustMark(t *testing.T, m *MemoryStore, sig string, exp time.Time, want bool) {
	t.Helper()
	fresh, err := m.MarkUsed(t.Context(), sig, exp)
	if err != nil || fresh != want {
		t.Fatalf("MarkUsed(%q) = (%t, %v), want (%t, nil)", sig, fresh, err, want)
	}
}

func TestMemoryStoreFullRefusesAndKeepsSpends(t *testing.T) {
	m, c := newTestStore(2)
	exp := c.t.Add(time.Hour)
	mustMark(t, m, "a", exp, true)
	mustMark(t, m, "b", exp, true)

	fresh, err := m.MarkUsed(t.Context(), "c", exp)
	if fresh || !errors.Is(err, ErrStoreFull) {
		t.Fatalf("MarkUsed at the bound = (%t, %v), want (false, ErrStoreFull)", fresh, err)
	}
	mustMark(t, m, "a", exp, false) // a replay while full is a replay, not full
	if n := m.Len(); n != 2 {
		t.Fatalf("Len = %d, want 2", n)
	}

	c.t = c.t.Add(time.Hour + time.Second)
	mustMark(t, m, "c", c.t.Add(time.Hour), true)
	if n := m.Len(); n != 1 {
		t.Fatalf("Len after the sweep = %d, want 1", n)
	}
}

func TestMemoryStoreSweepsOutOfOrderExpiries(t *testing.T) {
	m, c := newTestStore(10)
	start := c.t
	mustMark(t, m, "x", start.Add(3*time.Minute), true)
	mustMark(t, m, "y", start.Add(time.Minute), true)
	mustMark(t, m, "z", start.Add(2*time.Minute), true)

	c.t = start.Add(90 * time.Second)
	mustMark(t, m, "w", c.t.Add(time.Hour), true)
	if n := m.Len(); n != 3 {
		t.Fatalf("Len = %d, want 3 (x, z, w)", n)
	}
	mustMark(t, m, "x", c.t.Add(time.Hour), false)
	mustMark(t, m, "y", c.t.Add(time.Hour), true) // swept, so forgotten
}

func TestMemoryStoreSkipsAlreadyExpired(t *testing.T) {
	m, c := newTestStore(1)
	mustMark(t, m, "old", c.t.Add(-time.Minute), true)
	if n := m.Len(); n != 0 {
		t.Fatalf("Len = %d, want 0", n)
	}
	mustMark(t, m, "live", c.t.Add(time.Hour), true) // the expired one held no slot
}
