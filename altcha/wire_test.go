package altcha_test

import (
	"bytes"
	"context"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/meysam81/x/altcha"
	"github.com/meysam81/x/altcha/storetest"
)

var update = flag.Bool("update", false, "rewrite testdata/vector.json")

const (
	vectorPath = "testdata/vector.json"
	// vectorExpiry is Unix time 2100-01-01T00:00:00Z, so a stored vector
	// stays unexpired for as long as anyone will run it.
	vectorExpiry = 4102444800
	vectorCost   = 5000
)

// vectorNow is the issue time of the vector's challenge.
func vectorNow() time.Time {
	return time.Unix(vectorExpiry, 0).Add(-altcha.DefaultTTL)
}

// vector is the known-answer file a browser-solver test loads.
type vector struct {
	HMACKey    string          `json:"hmacKey"`
	Challenge  json.RawMessage `json:"challenge"`
	Payload    string          `json:"payload"`
	Counter    int             `json:"counter"`
	DerivedKey string          `json:"derivedKey"`
}

// refSolution is what the reference solver found.
type refSolution struct {
	Counter    int
	DerivedKey string
	Payload    string
}

// referenceSolve is a clean-room client: it uses only the standard library
// and the wire format as documented. It parses the challenge into untyped
// maps and serialises them again, so key order and number formatting differ
// from what the server sent.
func referenceSolve(t *testing.T, challengeJSON []byte) refSolution {
	t.Helper()
	var ch map[string]any
	if err := json.Unmarshal(challengeJSON, &ch); err != nil {
		t.Fatalf("challenge is not JSON: %v", err)
	}
	params, ok := ch["parameters"].(map[string]any)
	if !ok {
		t.Fatalf("challenge has no parameters object: %s", challengeJSON)
	}
	str := func(k string) string {
		s, _ := params[k].(string)
		return s
	}
	num := func(k string) int {
		f, _ := params[k].(float64)
		return int(f)
	}
	nonce, err := hex.DecodeString(str("nonce"))
	if err != nil {
		t.Fatalf("nonce: %v", err)
	}
	salt, err := hex.DecodeString(str("salt"))
	if err != nil {
		t.Fatalf("salt: %v", err)
	}
	cost, keyLength, prefix := num("cost"), num("keyLength"), str("keyPrefix")
	if str("algorithm") != "PBKDF2/SHA-256" {
		t.Fatalf("algorithm %q is not PBKDF2/SHA-256", str("algorithm"))
	}

	for counter := range uint64(1) << 32 {
		password := binary.BigEndian.AppendUint32(bytes.Clone(nonce), uint32(counter))
		key, err := pbkdf2.Key(sha256.New, string(password), salt, cost, keyLength)
		if err != nil {
			t.Fatalf("pbkdf2: %v", err)
		}
		derived := hex.EncodeToString(key)
		if !strings.HasPrefix(derived, prefix) {
			continue
		}
		raw, err := json.Marshal(map[string]any{
			"challenge": ch,
			"solution":  map[string]any{"counter": counter, "derivedKey": derived, "time": 1},
		})
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}
		return refSolution{
			Counter:    int(counter),
			DerivedKey: derived,
			Payload:    base64.StdEncoding.EncodeToString(raw),
		}
	}
	t.Fatal("no counter solves the challenge")
	return refSolution{}
}

func vectorService(t *testing.T, key string) (*altcha.Service, altcha.ReplayStore) {
	t.Helper()
	store := storetest.NewMemory()
	svc, err := altcha.New(altcha.Config{
		HMACKey: key,
		Cost:    vectorCost,
		Now:     vectorNow,
	}, store)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return svc, store
}

func TestReferenceSolver(t *testing.T) {
	key, err := altcha.RandomKey()
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := vectorService(t, key)
	ch, err := svc.NewChallenge()
	if err != nil {
		t.Fatal(err)
	}
	raw := marshal(t, ch)
	if ch.Parameters.Cost != vectorCost {
		t.Fatalf("cost = %d, want %d", ch.Parameters.Cost, vectorCost)
	}

	sol := referenceSolve(t, raw)
	if err := svc.Verify(context.Background(), sol.Payload); err != nil {
		t.Fatalf("Verify of the clean-room payload = %v, want nil", err)
	}
}

func TestVector(t *testing.T) {
	raw, err := os.ReadFile(vectorPath)
	if err != nil {
		t.Fatalf("read vector (run: go test -run TestWriteVector -update): %v", err)
	}
	var v vector
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatalf("parse vector: %v", err)
	}
	svc, _ := vectorService(t, v.HMACKey)

	ctx := context.Background()
	if err := svc.Verify(ctx, v.Payload); err != nil {
		t.Fatalf("Verify = %v, want nil", err)
	}
	if err := svc.Verify(ctx, v.Payload); !errors.Is(err, altcha.ErrReplayed) {
		t.Fatalf("second Verify = %v, want ErrReplayed", err)
	}

	// The stored answer must still be what the documented derivation gives.
	sol := referenceSolve(t, v.Challenge)
	if sol.Counter != v.Counter || sol.DerivedKey != v.DerivedKey {
		t.Fatalf("derivation drifted: got counter %d key %s, vector has %d %s",
			sol.Counter, sol.DerivedKey, v.Counter, v.DerivedKey)
	}
}

// TestWriteVector regenerates the vector. Run it by hand, never in CI.
func TestWriteVector(t *testing.T) {
	if !*update {
		t.Skip("rewrites testdata/vector.json; run with -update")
	}
	key, err := altcha.RandomKey()
	if err != nil {
		t.Fatal(err)
	}
	svc, _ := vectorService(t, key)
	ch, err := svc.NewChallenge()
	if err != nil {
		t.Fatal(err)
	}
	if ch.Parameters.ExpiresAt != vectorExpiry {
		t.Fatalf("expiresAt = %d, want %d", ch.Parameters.ExpiresAt, vectorExpiry)
	}
	raw := marshal(t, ch)
	sol := referenceSolve(t, raw)
	// Check the payload before it is pinned.
	if err := svc.Verify(context.Background(), sol.Payload); err != nil {
		t.Fatalf("Verify = %v, want nil", err)
	}
	out, err := json.MarshalIndent(vector{
		HMACKey:    key,
		Challenge:  raw,
		Payload:    sol.Payload,
		Counter:    sol.Counter,
		DerivedKey: sol.DerivedKey,
	}, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll("testdata", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vectorPath, append(out, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
}
