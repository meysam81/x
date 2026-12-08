// Package altcha issues and verifies proof-of-work challenges, spending each
// once through a ReplayStore. NewMemoryStore is the store for a single
// process; a deployment with several replicas needs a shared one (an INSERT
// ... ON CONFLICT DO NOTHING on the signature, or Redis SET NX with an
// expiry). Rate-limit before Verify: it derives one key per call.
package altcha

import (
	"context"
	"time"
)

// ReplayStore remembers which challenge signatures have been spent.
type ReplayStore interface {
	// MarkUsed records signature as spent until expiresAt and reports whether
	// it was unspent. It must be atomic: of any number of concurrent calls
	// with one signature, exactly one returns fresh == true. The key is the
	// signature alone; expiresAt never changes the answer. An expiresAt in
	// the past is accepted (fresh on first use, no error). Entries may be
	// forgotten once expiresAt has passed. Service passes a time one minute
	// past the challenge's own expiry, so a spend is remembered past the
	// deadline even by a store whose clock runs up to a minute ahead.
	MarkUsed(ctx context.Context, signature string, expiresAt time.Time) (fresh bool, err error)
}
