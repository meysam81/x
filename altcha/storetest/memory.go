package storetest

import "github.com/meysam81/x/altcha"

// NewMemory returns the production in-memory store, altcha.NewMemoryStore; it
// is kept so existing tests compile.
func NewMemory() altcha.ReplayStore {
	return altcha.NewMemoryStore()
}
