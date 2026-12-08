// Package altcha issues and verifies proof-of-work challenges.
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
	// forgotten once expiresAt has passed.
	MarkUsed(ctx context.Context, signature string, expiresAt time.Time) (fresh bool, err error)
}
