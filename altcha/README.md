# altcha

Proof-of-work challenges for [ALTCHA](https://altcha.org) widgets, with a
once-only spend store. The package issues signed PBKDF2/SHA-256 challenges,
verifies the payload a client returns, and spends each challenge exactly once
through a `ReplayStore` you provide. HTTP handlers, routes and rate limiting are
yours.

```sh
go get github.com/meysam81/x/altcha
```

## Usage

```go
import (
	"context"
	"encoding/json"
	"errors"

	"github.com/meysam81/x/altcha"
	"github.com/meysam81/x/altcha/storetest"
)

// A random key suits one process. Processes that share a store share one
// fixed key instead, so each can verify what another issued.
key, err := altcha.RandomKey()
if err != nil {
	return err
}

// storetest.NewMemory suits tests and low volume only (see below); use a
// durable store in production.
svc, err := altcha.New(altcha.Config{HMACKey: key}, storetest.NewMemory())
if err != nil {
	return err
}

// Serve the challenge as JSON, with Cache-Control: no-store.
challenge, err := svc.NewChallenge()
if err != nil {
	return err
}
if err := json.NewEncoder(w).Encode(challenge); err != nil { // w: your http.ResponseWriter
	return err
}

// Later, with the payload string the client sends back.
switch err := svc.Verify(ctx, payload); {
case err == nil:
	// First valid payload for this challenge: let the request through.
case errors.Is(err, altcha.ErrReplayed):
	// A valid payload, but the challenge was already spent.
case errors.Is(err, altcha.ErrInvalid):
	// Malformed, forged, expired or unsolved.
default:
	// The store failed; the challenge may not be spent.
}
```

`storetest.NewMemory` is for tests and low volume. `MarkUsed` sweeps every entry
under one mutex on each call, so it costs O(n) in the spends made within the
TTL plus a minute. The package imports `testing`, and the store forgets on
restart: a restarted process with a fixed `HMACKey` accepts each pre-restart
solution once more until it expires. Pair it with `RandomKey`, or use a durable
store. In production, point `ReplayStore` at an indexed store: `INSERT ... ON
CONFLICT DO NOTHING` on the signature with an expiry column, or Redis `SET NX`
with an expiry.

`Config` sets `HMACKey` (at least 32 bytes), `TTL` (default 10 minutes), `Cost`
(PBKDF2 iterations, default 5000, at most 10,000,000) and `Now` (default
`time.Now`). A bad `Config` or a nil store makes `New` return an error wrapping
`ErrConfig`. Services that share one `HMACKey` must issue with one
configuration: the signed parameters are not pinned to the verifying `Config`.

### Cost and rate limiting

`Cost` sets the work a client does and the work `Verify` redoes: each call that
gets past the cheap checks derives one key at the challenge's own cost, so
callers should rate-limit `Verify` (per client or per route), or an attacker can
make the server do that work for free. `MaxCost` keeps a misconfigured cost
from turning into a denial of service; a payload is refused above 4096
characters.

### Spending once

`Verify` records a valid payload's challenge signature in the `ReplayStore`. It
passes the store a time one minute past the challenge's expiry, so a store
that forgets entries at that time, even by a clock that runs up to a minute
ahead, still remembers the spend while `Verify` would accept the challenge. A failed
attempt (malformed, unsolved, expired) never reaches the store and spends
nothing.

### Writing a ReplayStore

```go
type Store struct{ /* a database, a cache, ... */ }

// MarkUsed records signature as spent until expiresAt and reports whether it
// was unspent. It must be atomic: of any number of concurrent calls with one
// signature, exactly one returns fresh == true. The key is the signature
// alone; expiresAt never changes the answer, and entries may be forgotten
// once it has passed.
func (s *Store) MarkUsed(ctx context.Context, signature string, expiresAt time.Time) (bool, error) {
	// e.g. INSERT ... ON CONFLICT DO NOTHING, and report rows affected == 1.
}
```

Check it against the contract in the store's own tests:

```go
func TestStoreConforms(t *testing.T) {
	storetest.Run(t, func() altcha.ReplayStore { return newTestStore(t) })
}
```

The factory must return an empty store each time it is called.

## Wire format

The contract for every client.

### Challenge

The server sends this JSON:

```json
{"parameters":{"algorithm":"PBKDF2/SHA-256","nonce":"<32 hex>","salt":"<32 hex>","cost":5000,"keyLength":32,"keyPrefix":"00","expiresAt":1796693403},"signature":"<64 hex>"}
```

`nonce` and `salt` are the hex of 16 random bytes. `cost` and `keyLength` are
integers (`keyLength` is 32). `keyPrefix` is a lowercase hex string.
`expiresAt` is Unix seconds. `signature` is the lowercase hex HMAC-SHA-256 over
the canonical (key-sorted) JSON of `parameters`.

### What the solver computes

For `counter = 0, 1, 2, ...` (up to 2^32-1):

1. `password` is `hexDecode(nonce)` (16 bytes) followed by `counter` as 4 bytes,
   big-endian.
2. `key` is PBKDF2 with SHA-256 (HMAC-SHA-256 as the PRF), the password above,
   `hexDecode(salt)` as the salt, `cost` iterations and `keyLength` bytes of
   output. With WebCrypto: `importKey("raw", password, "PBKDF2", false,
   ["deriveBits"])`, then `deriveBits({name: "PBKDF2", hash: "SHA-256", salt,
   iterations: cost}, key, keyLength * 8)`. Import a new key per counter, since
   the password changes.
3. Stop at the first counter where `lowercaseHex(key)` starts with `keyPrefix`.
   With prefix `00` that takes about 256 tries on average; `cost` sets the work
   per try.
4. `derivedKey` is the lowercase hex of that key (64 characters). Uppercase is
   refused.

### Payload

The client returns this JSON object:

```json
{"challenge":<the challenge object as received>,"solution":{"counter":200,"derivedKey":"<64 lowercase hex>","time":151}}
```

`time` is the milliseconds spent; it is optional and ignored. Serialise the
object as UTF-8 and encode it as standard base64 with padding
(`btoa(JSON.stringify(...))`). The challenge is echoed with unchanged values;
key order does not matter, because the signature is computed over key-sorted
JSON. `Verify` also accepts unpadded and URL-safe base64. A real payload is
about 550 characters.

### Test vector

`testdata/vector.json` is a known answer for a browser-solver test:
`hmacKey` (public: never use it as a real key), a `challenge` (cost 5000,
`expiresAt` 4102444800, the year 2100), its `payload`, and the `counter` and `derivedKey` a correct solver finds. A
client solver given `challenge` must reach the same `counter` and
`derivedKey`. `wire_test.go` checks the vector, and also solves fresh
challenges with a standard-library-only solver written from this section
alone.
