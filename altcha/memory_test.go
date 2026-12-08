package altcha_test

import (
	"testing"
	"time"

	"github.com/meysam81/x/altcha"
	"github.com/meysam81/x/altcha/storetest"
)

func TestMemoryStoreConforms(t *testing.T) {
	storetest.Run(t, func() altcha.ReplayStore { return altcha.NewMemoryStore() })
}

// The service's clock, not time.Now, ages entries: a clock in the year 2100
// would never expire anything on wall time.
func TestMemoryStoreFollowsServiceClock(t *testing.T) {
	c := newClock(time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC))
	store := altcha.NewMemoryStore()
	svc, err := altcha.New(altcha.Config{HMACKey: testKey, Cost: 1, Now: c.now}, store)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	verify := func() {
		t.Helper()
		if err := svc.Verify(t.Context(), encode(t, issueSolved(t, svc))); err != nil {
			t.Fatalf("Verify: %v", err)
		}
	}
	verify()
	if n := store.Len(); n != 1 {
		t.Fatalf("Len after first spend = %d, want 1", n)
	}
	c.advance(altcha.DefaultTTL + 2*time.Minute)
	verify()
	if n := store.Len(); n != 1 {
		t.Fatalf("Len after the first spend aged out = %d, want 1", n)
	}
}
