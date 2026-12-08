package storetest_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/meysam81/x/altcha"
	"github.com/meysam81/x/altcha/storetest"
)

func TestMemoryConforms(t *testing.T) {
	storetest.Run(t, storetest.NewMemory)
}

type alwaysFresh struct{}

func (alwaysFresh) MarkUsed(context.Context, string, time.Time) (bool, error) { return true, nil }

type neverFresh struct{}

func (neverFresh) MarkUsed(context.Context, string, time.Time) (bool, error) { return false, nil }

type lastOnly struct {
	mu   sync.Mutex
	last string
	set  bool
}

func (s *lastOnly) MarkUsed(_ context.Context, sig string, _ time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fresh := !s.set || s.last != sig
	s.last, s.set = sig, true
	return fresh, nil
}

type sharedSlot struct {
	mu    sync.Mutex
	spent bool
}

func (s *sharedSlot) MarkUsed(context.Context, string, time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	fresh := !s.spent
	s.spent = true
	return fresh, nil
}

type expiryKey struct {
	sig string
	exp int64
}

type keyedWithExpiry struct {
	mu   sync.Mutex
	seen map[expiryKey]bool
}

func (s *keyedWithExpiry) MarkUsed(_ context.Context, sig string, exp time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil {
		s.seen = map[expiryKey]bool{}
	}
	k := expiryKey{sig, exp.UnixNano()}
	fresh := !s.seen[k]
	s.seen[k] = true
	return fresh, nil
}

type checkThenSet struct {
	mu   sync.Mutex
	seen map[string]bool
}

func (s *checkThenSet) get(sig string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.seen[sig]
}

func (s *checkThenSet) set(sig string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.seen == nil {
		s.seen = map[string]bool{}
	}
	s.seen[sig] = true
}

func (s *checkThenSet) MarkUsed(_ context.Context, sig string, _ time.Time) (bool, error) {
	fresh := !s.get(sig)
	time.Sleep(time.Millisecond)
	s.set(sig)
	return fresh, nil
}

var mutants = []struct {
	name  string
	check string
	store func() altcha.ReplayStore
}{
	{"alwaysFresh", "replay is not fresh", func() altcha.ReplayStore { return alwaysFresh{} }},
	{"neverFresh", "first use is fresh", func() altcha.ReplayStore { return neverFresh{} }},
	{"lastOnly", "replay is not fresh", func() altcha.ReplayStore { return &lastOnly{} }},
	{"sharedSlot", "signatures are independent", func() altcha.ReplayStore { return &sharedSlot{} }},
	{"keyedWithExpiry", "expiry does not change the answer", func() altcha.ReplayStore { return &keyedWithExpiry{} }},
	{"checkThenSet", "concurrent spends have one winner", func() altcha.ReplayStore { return &checkThenSet{} }},
}

func TestEveryCheckHasAMutant(t *testing.T) {
	for _, m := range mutants {
		t.Run(m.name, func(t *testing.T) {
			for _, f := range storetest.Check(m.store) {
				if f.Check == m.check {
					return
				}
			}
			t.Errorf("mutant %s did not fail check %q", m.name, m.check)
		})
	}
}

func TestMutantTableCoversEveryCheck(t *testing.T) {
	named := map[string]bool{}
	for _, m := range mutants {
		named[m.check] = true
	}
	for _, c := range storetest.CheckNames {
		if !named[c] {
			t.Errorf("check %q has no mutant", c)
		}
		delete(named, c)
	}
	for c := range named {
		t.Errorf("mutant names unknown check %q", c)
	}
}
