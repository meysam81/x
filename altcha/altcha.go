package altcha

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	lib "github.com/altcha-org/altcha-lib-go/v2"
)

// Challenge is a signed challenge. json.Marshal emits the form a client
// solves: an object of "parameters" (algorithm, nonce, salt, cost,
// keyLength, keyPrefix, expiresAt) and "signature".
type Challenge = lib.Challenge

const (
	// Algorithm is the key derivation a client runs: PBKDF2 with SHA-256.
	Algorithm = "PBKDF2/SHA-256"
	// KeyLength is the length of the derived key, in bytes.
	KeyLength = 32
	// KeyPrefix is the lowercase hex the derived key must start with.
	KeyPrefix = "00"
	// DefaultTTL is how long a challenge stays valid when Config.TTL is zero.
	DefaultTTL = 10 * time.Minute
	// DefaultCost is the PBKDF2 iteration count when Config.Cost is zero.
	DefaultCost = 5000
	// MaxCost is the highest Config.Cost New accepts, so that a
	// misconfigured cost fails New instead of denying service.
	MaxCost = 10_000_000
	// MinKeyLength is the shortest Config.HMACKey New accepts, in bytes.
	MinKeyLength = 32
	// MaxPayloadBytes is the longest payload string Verify accepts.
	MaxPayloadBytes = 4096
)

// replayGrace is how long past its expiry a spent challenge stays in the
// store. A store may forget an entry once the expiry it was given passes by
// its own clock, which can lead the Service's; without the grace, a replay
// just before the deadline by Config.Now could reach a store that has
// already forgotten the spend, and be taken as fresh.
const replayGrace = time.Minute

var (
	// ErrInvalid means the payload is malformed, forged, expired, unsolved
	// or oversized.
	ErrInvalid = errors.New("altcha: invalid")
	// ErrReplayed means the payload is valid but its challenge was already
	// spent.
	ErrReplayed = errors.New("altcha: replayed")
	// ErrConfig means New was given a Config or store it cannot run with.
	ErrConfig = errors.New("altcha: bad config")
)

// Config configures a Service.
type Config struct {
	// HMACKey signs challenges; at least MinKeyLength bytes. Every process
	// that verifies a challenge needs the key that signed it. A challenge
	// signed under this key but with another algorithm, cost, key length or
	// key prefix is refused, so services that share a key must share a Cost.
	HMACKey string
	// TTL is how long a challenge stays valid. Zero means DefaultTTL;
	// negative is ErrConfig.
	TTL time.Duration
	// Cost is the PBKDF2 iteration count, which sets the client's work.
	// Zero means DefaultCost; negative or above MaxCost is ErrConfig.
	Cost int
	// Now gives the issue time and the time the expiry is checked against;
	// nil means time.Now. The library behind Verify also checks expiresAt
	// against time.Now, so Now must never lag it: a clock frozen in the
	// past makes every challenge born expired.
	Now func() time.Time
}

// Service issues challenges and verifies solved payloads, spending each
// challenge once through a ReplayStore. It is safe for concurrent use.
type Service struct {
	cfg   Config
	store ReplayStore
}

// New returns a Service that signs with cfg.HMACKey and records spent
// challenges in store. A bad cfg or a nil store gives an error wrapping
// ErrConfig.
func New(cfg Config, store ReplayStore) (*Service, error) {
	switch {
	case len(cfg.HMACKey) < MinKeyLength:
		return nil, fmt.Errorf("%w: HMACKey is %d bytes, want at least %d", ErrConfig, len(cfg.HMACKey), MinKeyLength)
	case cfg.TTL < 0:
		return nil, fmt.Errorf("%w: negative TTL %v", ErrConfig, cfg.TTL)
	case cfg.Cost < 0 || cfg.Cost > MaxCost:
		return nil, fmt.Errorf("%w: Cost %d outside 0..%d", ErrConfig, cfg.Cost, MaxCost)
	case store == nil:
		return nil, fmt.Errorf("%w: nil ReplayStore", ErrConfig)
	}
	if cfg.TTL == 0 {
		cfg.TTL = DefaultTTL
	}
	if cfg.Cost == 0 {
		cfg.Cost = DefaultCost
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if c, ok := store.(interface{ setClock(func() time.Time) }); ok {
		c.setClock(cfg.Now)
	}
	return &Service{cfg: cfg, store: store}, nil
}

// RandomKey returns 32 random bytes as 64 hex characters, an HMACKey for a
// single process. A key generated per process makes every outstanding
// challenge invalid after a restart and across replicas: the client sees
// ErrInvalid (bad signature), indistinguishable from a forgery, and must fetch
// a new challenge. More than one replica needs one fixed shared key and a
// shared ReplayStore.
func RandomKey() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("altcha: random key: %w", err)
	}
	return hex.EncodeToString(b), nil
}

// NewChallenge issues a signed challenge that expires TTL from now.
func (s *Service) NewChallenge() (Challenge, error) {
	expiresAt := s.cfg.Now().Add(s.cfg.TTL)
	ch, err := lib.CreateChallenge(lib.CreateChallengeOptions{
		Algorithm:           Algorithm,
		Cost:                s.cfg.Cost,
		KeyLength:           KeyLength,
		KeyPrefix:           KeyPrefix,
		ExpiresAt:           &expiresAt,
		DeriveKey:           lib.DeriveKeyPBKDF2(),
		HMACSignatureSecret: s.cfg.HMACKey,
	})
	if err != nil {
		return Challenge{}, fmt.Errorf("altcha: create challenge: %w", err)
	}
	return ch, nil
}

// Verify checks a client's solved challenge and spends it. The payload is
// the JSON {"challenge":<as issued>,"solution":{"counter":<n>,
// "derivedKey":"<lowercase hex>"}} in base64, standard or URL-safe, padded
// or not.
//
// It returns nil for the first valid payload of a challenge, ErrReplayed for
// a valid payload whose challenge was already spent, and an error wrapping
// ErrInvalid for a malformed, forged, expired, unsolved or oversized one. A
// store failure is returned wrapped and matches neither. A payload refused
// with ErrInvalid never reaches the store, so a failed attempt does not
// spend its challenge. A store that is full returns ErrStoreFull, wrapped; the
// challenge is not spent.
//
// A failed verification never spends the challenge, so one solved challenge
// can be submitted with any number of wrong solutions, each costing one PBKDF2
// derivation at the challenge's cost. Rate-limit before Verify (per client and
// per route), not after.
//
// The text inside an ErrInvalid error names the reason (bad signature,
// expired, unsolved). Log it, never return it to the client: send one fixed
// message.
func (s *Service) Verify(ctx context.Context, payload string) error {
	p, err := s.parse(payload)
	if err != nil {
		return err
	}
	res, err := lib.VerifySolution(lib.VerifySolutionOptions{
		Challenge:           p.Challenge,
		Solution:            p.Solution,
		DeriveKey:           lib.DeriveKeyPBKDF2(),
		HMACSignatureSecret: s.cfg.HMACKey,
	})
	if err != nil {
		return fmt.Errorf("%w: %w", ErrInvalid, err)
	}
	if !res.Verified {
		return fmt.Errorf("%w: %s", ErrInvalid, refusal(res))
	}
	// Checked again after the key derivation: a store may forget a spent
	// challenge once it expires, so an expired one must never reach it.
	expiresAt := time.Unix(p.Challenge.Parameters.ExpiresAt, 0)
	if s.expired(expiresAt) {
		return fmt.Errorf("%w: expired", ErrInvalid)
	}
	fresh, err := s.store.MarkUsed(ctx, p.Challenge.Signature, expiresAt.Add(replayGrace))
	if err != nil {
		return fmt.Errorf("altcha: spend challenge: %w", err)
	}
	if !fresh {
		return ErrReplayed
	}
	return nil
}

// parse decodes payload and makes the checks that need no key derivation.
func (s *Service) parse(payload string) (lib.Payload, error) {
	var p lib.Payload
	if len(payload) > MaxPayloadBytes {
		return p, fmt.Errorf("%w: payload over %d bytes", ErrInvalid, MaxPayloadBytes)
	}
	raw, err := decodeBase64(payload)
	if err != nil {
		return p, fmt.Errorf("%w: payload is not base64", ErrInvalid)
	}
	if err := json.Unmarshal(raw, &p); err != nil {
		return p, fmt.Errorf("%w: payload is not a challenge and solution", ErrInvalid)
	}
	switch expiresAt := p.Challenge.Parameters.ExpiresAt; {
	case p.Challenge.Signature == "":
		return p, fmt.Errorf("%w: unsigned challenge", ErrInvalid)
	case expiresAt == 0: // the library reads 0 as never expiring
		return p, fmt.Errorf("%w: challenge without expiry", ErrInvalid)
	case s.expired(time.Unix(expiresAt, 0)):
		return p, fmt.Errorf("%w: expired", ErrInvalid)
	case !s.pinned(p.Challenge.Parameters):
		return p, fmt.Errorf("%w: parameters differ from the service's", ErrInvalid)
	case p.Solution.Counter < 0 || int64(p.Solution.Counter) > math.MaxUint32:
		// The library hashes the counter as a uint32, which would wrap.
		return p, fmt.Errorf("%w: counter out of range", ErrInvalid)
	}
	return p, nil
}

// pinned reports whether p carries the algorithm, cost, key length and key
// prefix this service issues. The expiry, nonce and salt are not pinned: a
// verifier's TTL may differ from the issuer's.
func (s *Service) pinned(p lib.ChallengeParameters) bool {
	return p.Algorithm == Algorithm && p.Cost == s.cfg.Cost &&
		p.KeyLength == KeyLength && p.KeyPrefix == KeyPrefix
}

// expired reports whether expiresAt has been reached by Config.Now.
func (s *Service) expired(expiresAt time.Time) bool {
	return !s.cfg.Now().Before(expiresAt)
}

// refusal names why the library did not verify a solution.
func refusal(res lib.VerifySolutionResult) string {
	switch {
	case res.Expired:
		return "expired"
	case res.InvalidSignature != nil && *res.InvalidSignature:
		return "bad signature"
	default:
		return "unsolved"
	}
}

// decodeBase64 decodes standard or URL-safe base64, padded or not.
func decodeBase64(s string) ([]byte, error) {
	s = strings.TrimRight(s, "=")
	if strings.ContainsAny(s, "-_") {
		return base64.RawURLEncoding.DecodeString(s)
	}
	return base64.RawStdEncoding.DecodeString(s)
}
