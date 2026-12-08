package altcha_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	lib "github.com/altcha-org/altcha-lib-go/v2"

	"github.com/meysam81/x/altcha"
	"github.com/meysam81/x/altcha/storetest"
)

var (
	testKey      = strings.Repeat("k", altcha.MinKeyLength)
	errStoreDown = errors.New("store down")
	hex32        = regexp.MustCompile(`^[0-9a-f]{32}$`)
	hex64        = regexp.MustCompile(`^[0-9a-f]{64}$`)
)

// countingStore wraps the reference store, counts MarkUsed calls and fails
// them while down is set.
type countingStore struct {
	inner altcha.ReplayStore
	calls atomic.Int64
	down  atomic.Bool
}

func (s *countingStore) MarkUsed(ctx context.Context, sig string, exp time.Time) (bool, error) {
	s.calls.Add(1)
	if s.down.Load() {
		return false, errStoreDown
	}
	return s.inner.MarkUsed(ctx, sig, exp)
}

// clock stands still at the time the test last set.
type clock struct{ ns atomic.Int64 }

func newClock(t time.Time) *clock {
	c := &clock{}
	c.set(t)
	return c
}

func (c *clock) now() time.Time          { return time.Unix(0, c.ns.Load()) }
func (c *clock) set(t time.Time)         { c.ns.Store(t.UnixNano()) }
func (c *clock) advance(d time.Duration) { c.ns.Add(int64(d)) }

// clockedStore is storetest's memory store on an injectable clock.
type clockedStore struct {
	mu    sync.Mutex
	now   func() time.Time
	spent map[string]time.Time
}

func (s *clockedStore) MarkUsed(_ context.Context, sig string, exp time.Time) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	for k, e := range s.spent {
		if e.Before(now) {
			delete(s.spent, k)
		}
	}
	if _, ok := s.spent[sig]; ok {
		return false, nil
	}
	s.spent[sig] = exp
	return true, nil
}

// newService returns a Service over a fresh countingStore. An unset HMACKey
// becomes testKey and an unset Cost becomes 1, so challenges solve fast.
func newService(t testing.TB, cfg altcha.Config) (*altcha.Service, *countingStore) {
	t.Helper()
	if cfg.HMACKey == "" {
		cfg.HMACKey = testKey
	}
	if cfg.Cost == 0 {
		cfg.Cost = 1
	}
	store := &countingStore{inner: storetest.NewMemory()}
	svc, err := altcha.New(cfg, store)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc, store
}

func issue(t testing.TB, svc *altcha.Service) altcha.Challenge {
	t.Helper()
	ch, err := svc.NewChallenge()
	if err != nil {
		t.Fatalf("NewChallenge: %v", err)
	}
	return ch
}

// solve brute-forces ch the way a client does.
func solve(t testing.TB, ch altcha.Challenge) lib.Solution {
	t.Helper()
	sol, err := lib.SolveChallenge(lib.SolveChallengeOptions{
		Challenge: ch,
		DeriveKey: lib.DeriveKeyPBKDF2(),
		Timeout:   time.Minute,
	})
	if err != nil {
		t.Fatalf("SolveChallenge: %v", err)
	}
	if sol == nil {
		t.Fatal("SolveChallenge timed out")
	}
	return *sol
}

// issueSolved issues a challenge from svc and solves it.
func issueSolved(t testing.TB, svc *altcha.Service) lib.Payload {
	t.Helper()
	ch := issue(t, svc)
	return lib.Payload{Challenge: ch, Solution: solve(t, ch)}
}

func marshal(t testing.TB, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	return b
}

// encode serialises v as JSON in padded standard base64, as btoa does.
func encode(t testing.TB, v any) string {
	t.Helper()
	return base64.StdEncoding.EncodeToString(marshal(t, v))
}

// solved issues a challenge from svc and returns its solved payload.
func solved(t *testing.T, svc *altcha.Service) (payload string, ch altcha.Challenge) {
	t.Helper()
	p := issueSolved(t, svc)
	return encode(t, p), p.Challenge
}

// withSolution returns the payload for ch with solutionJSON as its solution,
// for values lib.Solution cannot hold.
func withSolution(t testing.TB, ch altcha.Challenge, solutionJSON string) string {
	t.Helper()
	return encode(t, map[string]json.RawMessage{
		"challenge": marshal(t, ch),
		"solution":  json.RawMessage(solutionJSON),
	})
}

// padded returns p's payload with its JSON padded by trailing spaces (still
// valid JSON) so that the padded base64 is exactly size characters, a
// multiple of 4.
func padded(t testing.TB, p lib.Payload, size int) string {
	t.Helper()
	raw := marshal(t, p)
	n := size / 4 * 3
	if len(raw) > n {
		t.Fatalf("payload JSON is %d bytes, cannot pad to %d", len(raw), n)
	}
	return base64.StdEncoding.EncodeToString(append(raw, bytes.Repeat([]byte(" "), n-len(raw))...))
}

// wantRefused fails t unless Verify(payload) wraps ErrInvalid without
// calling the store.
func wantRefused(t *testing.T, svc *altcha.Service, store *countingStore, payload string) {
	t.Helper()
	before := store.calls.Load()
	if err := svc.Verify(t.Context(), payload); !errors.Is(err, altcha.ErrInvalid) {
		t.Errorf("Verify = %v, want ErrInvalid", err)
	}
	if n := store.calls.Load() - before; n != 0 {
		t.Errorf("store called %d times, want 0", n)
	}
}

func TestIssuedChallengeVerifiesOnce(t *testing.T) {
	svc, _ := newService(t, altcha.Config{})
	payload, _ := solved(t, svc)
	if err := svc.Verify(t.Context(), payload); err != nil {
		t.Fatalf("first Verify = %v, want nil", err)
	}
	if err := svc.Verify(t.Context(), payload); !errors.Is(err, altcha.ErrReplayed) {
		t.Fatalf("second Verify = %v, want ErrReplayed", err)
	}
}

func TestExpiredRefused(t *testing.T) {
	t.Run("issued an hour ago", func(t *testing.T) {
		// Now lags the wall clock (Config forbids it) so that Verify's own
		// check still sees the challenge as live: only the library's
		// wall-clock check, reported as Expired, refuses it.
		svc, store := newService(t, altcha.Config{Now: func() time.Time { return time.Now().Add(-time.Hour) }})
		payload, _ := solved(t, svc)
		wantRefused(t, svc, store, payload)
	})
	t.Run("spent, then replayed after expiry", func(t *testing.T) {
		// A store may forget a spent challenge once it expires, so an
		// expired replay must be refused before it reaches the store.
		c := newClock(time.Now())
		svc, store := newService(t, altcha.Config{Now: c.now})
		payload, _ := solved(t, svc)
		if err := svc.Verify(t.Context(), payload); err != nil {
			t.Fatalf("first Verify = %v, want nil", err)
		}
		c.advance(altcha.DefaultTTL + time.Second)
		wantRefused(t, svc, store, payload)
	})
	t.Run("expires while its proof is checked", func(t *testing.T) {
		// Each Now call moves the clock 6 minutes on: issued at 0, live at
		// the checks before the key derivation (6), expired by the spend (12).
		c := newClock(time.Now())
		svc, store := newService(t, altcha.Config{
			TTL: 10 * time.Minute,
			Now: func() time.Time {
				now := c.now()
				c.advance(6 * time.Minute)
				return now
			},
		})
		payload, _ := solved(t, svc)
		wantRefused(t, svc, store, payload)
	})
}

func TestReplayAtExpiryStaysSpent(t *testing.T) {
	// A store may forget an entry once the expiry it was given passes by its
	// own clock, which can lead the Service's: here a replay 1ms before
	// expiresAt by Config.Now reaches a store whose clock is 1ms past it.
	svcClock, storeClock := newClock(time.Now()), newClock(time.Now())
	store := &clockedStore{now: storeClock.now, spent: map[string]time.Time{}}
	svc, err := altcha.New(altcha.Config{HMACKey: testKey, Cost: 1, Now: svcClock.now}, store)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	payload, ch := solved(t, svc)
	if err := svc.Verify(t.Context(), payload); err != nil {
		t.Fatalf("first Verify = %v, want nil", err)
	}

	expiresAt := time.Unix(ch.Parameters.ExpiresAt, 0)
	svcClock.set(expiresAt.Add(-time.Millisecond))
	storeClock.set(expiresAt.Add(time.Millisecond))
	if err := svc.Verify(t.Context(), payload); !errors.Is(err, altcha.ErrReplayed) {
		t.Fatalf("replay at the deadline: Verify = %v, want ErrReplayed", err)
	}
}

func TestForgedPayloads(t *testing.T) {
	svc, store := newService(t, altcha.Config{})
	costly, costlyStore := newService(t, altcha.Config{Cost: altcha.DefaultCost})
	other, _ := newService(t, altcha.Config{HMACKey: strings.Repeat("o", altcha.MinKeyLength)})

	flipped := issueSolved(t, svc)
	sig := []byte(flipped.Challenge.Signature)
	if sig[0] == '0' {
		sig[0] = '1'
	} else {
		sig[0] = '0'
	}
	flipped.Challenge.Signature = string(sig)

	cheap := issue(t, costly)
	cheap.Parameters.Cost = 1

	sha512 := issue(t, svc)
	sha512.Parameters.Algorithm = "PBKDF2/SHA-512"

	noExpiry := issueSolved(t, svc)
	noExpiry.Challenge.Parameters.ExpiresAt = 0

	// Signed with the service's own key but without an expiry: the library
	// accepts it, so only Verify's expiresAt check refuses it.
	unexpiring, err := lib.CreateChallenge(lib.CreateChallengeOptions{
		Algorithm:           altcha.Algorithm,
		Cost:                1,
		KeyLength:           altcha.KeyLength,
		KeyPrefix:           altcha.KeyPrefix,
		HMACSignatureSecret: testKey,
	})
	if err != nil {
		t.Fatalf("CreateChallenge: %v", err)
	}

	cases := []struct {
		name    string
		svc     *altcha.Service
		store   *countingStore
		payload string
	}{
		{"flipped signature character", svc, store, encode(t, flipped)},
		{"cost lowered to 1", costly, costlyStore, encode(t, lib.Payload{Challenge: cheap, Solution: solve(t, cheap)})},
		{"expiresAt removed", svc, store, encode(t, noExpiry)},
		{"algorithm changed", svc, store, encode(t, lib.Payload{Challenge: sha512, Solution: solve(t, sha512)})},
		{"signed under another key", svc, store, encode(t, issueSolved(t, other))},
		{"signed without expiresAt", svc, store, encode(t, lib.Payload{Challenge: unexpiring, Solution: solve(t, unexpiring)})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantRefused(t, c.svc, c.store, c.payload) })
	}
}

// fullStore is a store that is always at its bound.
type fullStore struct{}

func (fullStore) MarkUsed(context.Context, string, time.Time) (bool, error) {
	return false, altcha.ErrStoreFull
}

func TestStoreFullIsDistinct(t *testing.T) {
	svc, err := altcha.New(altcha.Config{HMACKey: testKey, Cost: 1}, fullStore{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	err = svc.Verify(t.Context(), encode(t, issueSolved(t, svc)))
	if !errors.Is(err, altcha.ErrStoreFull) {
		t.Fatalf("Verify = %v, want ErrStoreFull", err)
	}
	if errors.Is(err, altcha.ErrInvalid) || errors.Is(err, altcha.ErrReplayed) {
		t.Fatalf("ErrStoreFull must not match ErrInvalid or ErrReplayed: %v", err)
	}
}

// A challenge signed under the service's own key but issued with other
// parameters (a staging service sharing the key, or a forged cheap one) is
// refused before the store and before any key derivation.
func TestParametersPinned(t *testing.T) {
	staging, _ := newService(t, altcha.Config{Cost: 1})
	prod, prodStore := newService(t, altcha.Config{Cost: 2})

	signed := func(mutate func(*lib.CreateChallengeOptions)) lib.Payload {
		t.Helper()
		expiresAt := time.Now().Add(time.Hour)
		opts := lib.CreateChallengeOptions{
			Algorithm:           altcha.Algorithm,
			Cost:                2,
			KeyLength:           altcha.KeyLength,
			KeyPrefix:           altcha.KeyPrefix,
			ExpiresAt:           &expiresAt,
			DeriveKey:           lib.DeriveKeyPBKDF2(),
			HMACSignatureSecret: testKey,
		}
		mutate(&opts)
		ch, err := lib.CreateChallenge(opts)
		if err != nil {
			t.Fatalf("CreateChallenge: %v", err)
		}
		return lib.Payload{Challenge: ch, Solution: solve(t, ch)}
	}

	cases := []struct {
		name    string
		payload lib.Payload
	}{
		{"cost 1 challenge, signed by the shared key", issueSolved(t, staging)},
		{"other algorithm", signed(func(o *lib.CreateChallengeOptions) { o.Algorithm = "PBKDF2/SHA-512" })},
		{"other key length", signed(func(o *lib.CreateChallengeOptions) { o.KeyLength = 16 })},
		{"other key prefix", signed(func(o *lib.CreateChallengeOptions) { o.KeyPrefix = "0" })},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantRefused(t, prod, prodStore, encode(t, c.payload)) })
	}

	if err := prod.Verify(t.Context(), encode(t, issueSolved(t, prod))); err != nil {
		t.Fatalf("control: the service's own challenge: %v", err)
	}
}

func TestUnsolvedRefused(t *testing.T) {
	svc, store := newService(t, altcha.Config{})
	p := issueSolved(t, svc)

	next := p
	next.Solution.Counter++
	zero := p
	zero.Solution.DerivedKey = strings.Repeat("0", 2*altcha.KeyLength)
	empty := p
	empty.Solution.DerivedKey = ""

	cases := []struct{ name, payload string }{
		{"next counter, old derivedKey", encode(t, next)},
		{"all-zero derivedKey", encode(t, zero)},
		{"empty derivedKey", encode(t, empty)},
		{"solution omitted", encode(t, map[string]altcha.Challenge{"challenge": p.Challenge})},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) { wantRefused(t, svc, store, c.payload) })
	}
}

func TestBadAttemptDoesNotSpend(t *testing.T) {
	svc, store := newService(t, altcha.Config{})
	p := issueSolved(t, svc)

	wrongCounter := p
	wrongCounter.Solution.Counter++
	badHex := p
	badHex.Solution.DerivedKey = strings.Repeat("z", 2*altcha.KeyLength)
	for _, bad := range []lib.Payload{wrongCounter, badHex} {
		wantRefused(t, svc, store, encode(t, bad))
	}

	if err := svc.Verify(t.Context(), encode(t, p)); err != nil {
		t.Fatalf("correct payload after bad attempts: Verify = %v, want nil", err)
	}
}

// malformedPayloads lists payloads Verify must refuse with ErrInvalid, built
// around the solved payload p.
func malformedPayloads(t testing.TB, p lib.Payload) []struct{ name, payload string } {
	t.Helper()
	counter := func(n int64) string {
		return withSolution(t, p.Challenge, fmt.Sprintf(`{"counter":%d,"derivedKey":%q}`, n, p.Solution.DerivedKey))
	}
	upper := p
	upper.Solution.DerivedKey = strings.ToUpper(p.Solution.DerivedKey)
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }

	return []struct{ name, payload string }{
		{"empty", ""},
		{"not base64", "!!!"},
		{"empty object", b64("{}")},
		{"null", b64("null")},
		{"array", b64("[]")},
		{"challenge is a number", b64(`{"challenge":1}`)},
		{"counter -1", counter(-1)},
		{"counter 4294967296", counter(4294967296)},
		// The library hashes the counter as a uint32, so these two derive
		// the solution's key: only Verify's range check refuses them.
		{"counter 2^32 above the solution", counter(int64(p.Solution.Counter) + 1<<32)},
		{"counter 2^32 below the solution", counter(int64(p.Solution.Counter) - 1<<32)},
		{"uppercase derivedKey", encode(t, upper)},
		{"MaxPayloadBytes+1 characters", strings.Repeat("A", altcha.MaxPayloadBytes+1)},
		{"solved, padded past MaxPayloadBytes", padded(t, p, altcha.MaxPayloadBytes+4)},
	}
}

func TestMalformedPayloads(t *testing.T) {
	svc, store := newService(t, altcha.Config{})
	for _, c := range malformedPayloads(t, issueSolved(t, svc)) {
		t.Run(c.name, func(t *testing.T) { wantRefused(t, svc, store, c.payload) })
	}
}

// FuzzVerify checks that no payload makes Verify panic and that a payload it
// refuses as ErrInvalid never reaches the store.
func FuzzVerify(f *testing.F) {
	svc, store := newService(f, altcha.Config{})
	p := issueSolved(f, svc)
	for _, c := range malformedPayloads(f, p) {
		f.Add(c.payload)
	}
	f.Add(encode(f, p))
	f.Fuzz(func(t *testing.T, payload string) {
		before := store.calls.Load()
		err := svc.Verify(t.Context(), payload)
		if errors.Is(err, altcha.ErrInvalid) {
			if n := store.calls.Load() - before; n != 0 {
				t.Errorf("Verify refused the payload as ErrInvalid but called the store %d times", n)
			}
		}
	})
}

func TestPayloadAtSizeCapVerifies(t *testing.T) {
	svc, _ := newService(t, altcha.Config{})
	payload := padded(t, issueSolved(t, svc), altcha.MaxPayloadBytes)
	if err := svc.Verify(t.Context(), payload); err != nil {
		t.Fatalf("Verify of a %d-character payload = %v, want nil", len(payload), err)
	}
}

func TestStoreErrorIsNeither(t *testing.T) {
	svc, store := newService(t, altcha.Config{})
	payload, _ := solved(t, svc)

	store.down.Store(true)
	err := svc.Verify(t.Context(), payload)
	if err == nil || errors.Is(err, altcha.ErrInvalid) || errors.Is(err, altcha.ErrReplayed) {
		t.Fatalf("Verify with a failing store = %v, want an error that is neither ErrInvalid nor ErrReplayed", err)
	}
	if !errors.Is(err, errStoreDown) {
		t.Errorf("Verify with a failing store = %v, want it to wrap the store's error", err)
	}

	store.down.Store(false)
	if err := svc.Verify(t.Context(), payload); err != nil {
		t.Fatalf("Verify after the store recovered = %v, want nil", err)
	}
}

func TestConcurrentVerifyOneWinner(t *testing.T) {
	const n = 16
	svc, _ := newService(t, altcha.Config{})
	payload, _ := solved(t, svc)
	ctx := t.Context()

	var (
		wg    sync.WaitGroup
		errs  [n]error
		start = make(chan struct{})
	)
	for i := range n {
		wg.Go(func() {
			<-start
			errs[i] = svc.Verify(ctx, payload)
		})
	}
	close(start)
	wg.Wait()

	var won, replayed int
	for i, err := range errs {
		switch {
		case err == nil:
			won++
		case errors.Is(err, altcha.ErrReplayed):
			replayed++
		default:
			t.Errorf("goroutine %d: Verify = %v", i, err)
		}
	}
	if won != 1 || replayed != n-1 {
		t.Fatalf("%d nil and %d ErrReplayed, want 1 and %d", won, replayed, n-1)
	}
}

func TestChallengeShape(t *testing.T) {
	const (
		cost = 1234
		ttl  = 3 * time.Minute
	)
	now := time.Now()
	svc, _ := newService(t, altcha.Config{Cost: cost, TTL: ttl, Now: func() time.Time { return now }})

	var got map[string]any
	if err := json.Unmarshal(marshal(t, issue(t, svc)), &got); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}
	if keys := slices.Sorted(maps.Keys(got)); !slices.Equal(keys, []string{"parameters", "signature"}) {
		t.Fatalf("top-level keys = %v", keys)
	}
	params, ok := got["parameters"].(map[string]any)
	if !ok {
		t.Fatalf("parameters = %#v, want an object", got["parameters"])
	}
	wantKeys := []string{"algorithm", "cost", "expiresAt", "keyLength", "keyPrefix", "nonce", "salt"}
	if keys := slices.Sorted(maps.Keys(params)); !slices.Equal(keys, wantKeys) {
		t.Fatalf("parameters keys = %v, want %v", keys, wantKeys)
	}

	want := map[string]any{
		"algorithm": altcha.Algorithm,
		"cost":      float64(cost),
		"keyLength": float64(altcha.KeyLength),
		"keyPrefix": altcha.KeyPrefix,
		"expiresAt": float64(now.Add(ttl).Unix()),
	}
	for k, v := range want {
		if params[k] != v {
			t.Errorf("parameters.%s = %#v, want %#v", k, params[k], v)
		}
	}
	for _, k := range []string{"nonce", "salt"} {
		if s, _ := params[k].(string); !hex32.MatchString(s) {
			t.Errorf("parameters.%s = %#v, want 32 lowercase hex", k, params[k])
		}
	}
	if s, _ := got["signature"].(string); !hex64.MatchString(s) {
		t.Errorf("signature = %#v, want 64 lowercase hex", got["signature"])
	}
}

func TestNewConfig(t *testing.T) {
	store := storetest.NewMemory()
	bad := []struct {
		name  string
		cfg   altcha.Config
		store altcha.ReplayStore
	}{
		{"31-byte HMACKey", altcha.Config{HMACKey: strings.Repeat("k", altcha.MinKeyLength-1)}, store},
		{"cost -1", altcha.Config{HMACKey: testKey, Cost: -1}, store},
		{"cost MaxCost+1", altcha.Config{HMACKey: testKey, Cost: altcha.MaxCost + 1}, store},
		{"negative TTL", altcha.Config{HMACKey: testKey, TTL: -time.Second}, store},
		{"nil store", altcha.Config{HMACKey: testKey}, nil},
	}
	for _, c := range bad {
		t.Run(c.name, func(t *testing.T) {
			if _, err := altcha.New(c.cfg, c.store); !errors.Is(err, altcha.ErrConfig) {
				t.Errorf("New = %v, want ErrConfig", err)
			}
		})
	}

	t.Run("zero TTL and cost take the defaults", func(t *testing.T) {
		now := time.Now()
		svc, err := altcha.New(altcha.Config{HMACKey: testKey, Now: func() time.Time { return now }}, store)
		if err != nil {
			t.Fatalf("New: %v", err)
		}
		params := issue(t, svc).Parameters
		if params.Cost != altcha.DefaultCost {
			t.Errorf("cost = %d, want DefaultCost %d", params.Cost, altcha.DefaultCost)
		}
		if want := now.Add(altcha.DefaultTTL).Unix(); params.ExpiresAt != want {
			t.Errorf("expiresAt = %d, want %d (now + DefaultTTL)", params.ExpiresAt, want)
		}
	})

	t.Run("MaxCost is accepted", func(t *testing.T) {
		if _, err := altcha.New(altcha.Config{HMACKey: testKey, Cost: altcha.MaxCost}, store); err != nil {
			t.Fatalf("New = %v, want nil", err)
		}
	})

	t.Run("RandomKey", func(t *testing.T) {
		keys := make([]string, 2)
		for i := range keys {
			k, err := altcha.RandomKey()
			if err != nil {
				t.Fatalf("RandomKey: %v", err)
			}
			if !hex64.MatchString(k) {
				t.Fatalf("RandomKey = %q, want 64 lowercase hex", k)
			}
			keys[i] = k
		}
		if keys[0] == keys[1] {
			t.Fatalf("two RandomKey calls returned %q", keys[0])
		}
		if _, err := altcha.New(altcha.Config{HMACKey: keys[0]}, store); err != nil {
			t.Fatalf("New with a RandomKey = %v, want nil", err)
		}
	})
}

// variantJSON returns p as JSON with an extra member that makes every other
// base64 variant differ from padded standard base64. A real payload's JSON
// holds no '>', '?' or '~', the only ASCII bytes whose base64 can contain
// '+' or '/', so the URL-safe alphabet alone would encode it unchanged; and
// a trailing space keeps the length off a multiple of 3, so it has padding.
func variantJSON(t *testing.T, p lib.Payload) []byte {
	t.Helper()
	raw := marshal(t, map[string]any{"challenge": p.Challenge, "solution": p.Solution, "note": "???~~~"})
	if len(raw)%3 == 0 {
		raw = append(raw, ' ')
	}
	return raw
}

func TestAcceptsBase64Variants(t *testing.T) {
	variants := []struct {
		name string
		enc  *base64.Encoding
	}{
		{"unpadded", base64.RawStdEncoding},
		{"URL-safe", base64.URLEncoding},
		{"URL-safe unpadded", base64.RawURLEncoding},
	}
	for _, v := range variants {
		t.Run(v.name, func(t *testing.T) {
			svc, _ := newService(t, altcha.Config{})
			raw := variantJSON(t, issueSolved(t, svc))
			payload := v.enc.EncodeToString(raw)
			if payload == base64.StdEncoding.EncodeToString(raw) {
				t.Fatalf("%s encodes like padded standard base64, so this proves nothing", v.name)
			}
			if err := svc.Verify(t.Context(), payload); err != nil {
				t.Fatalf("Verify = %v, want nil", err)
			}
		})
	}
}
