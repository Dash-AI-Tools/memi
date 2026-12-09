package core

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Config holds the settings the domain layer needs.
type Config struct {
	DefaultTimezone string // IANA name for new collections
	DefaultCurrency string // ISO 4217 code for new collections
	MaxUploadBytes  int64  // per-attachment cap
	BaseURL         string // public URL, used to build invite links
	AllowSignup     bool   // open registration without an invite
	BcryptCost      int    // password hashing cost; 0 means 12 (tests lower it)
	// Objects stores new raster image attachments; nil keeps every
	// attachment in PostgreSQL.
	Objects ObjectStore
}

// Service is the domain entry point. Every operation takes a context and, where
// authorization applies, an Actor.
type Service struct {
	pool *pgxpool.Pool
	cfg  Config
	now  func() time.Time // injectable clock; nil means time.Now

	purgeNow chan struct{} // wakes RunObjectPurger after deletes

	dummyOnce sync.Once
	dummy     []byte
}

// NewService builds a Service over an already-migrated pool.
func NewService(pool *pgxpool.Pool, cfg Config) *Service {
	if cfg.DefaultTimezone == "" {
		cfg.DefaultTimezone = "UTC"
	}
	if cfg.DefaultCurrency == "" {
		cfg.DefaultCurrency = "USD"
	}
	if cfg.BcryptCost == 0 {
		cfg.BcryptCost = 12
	}
	return &Service{pool: pool, cfg: cfg, purgeNow: make(chan struct{}, 1)}
}

// Config returns the service configuration.
func (s *Service) Config() Config { return s.cfg }

// clock returns the current time from the injectable clock.
func (s *Service) clock() time.Time {
	if s.now != nil {
		return s.now()
	}
	return time.Now()
}

// Pool exposes the connection pool (used by health checks).
func (s *Service) Pool() *pgxpool.Pool { return s.pool }

// Scope is an API token's permission level.
type Scope string

// Token scopes. Write includes read.
const (
	ScopeRead  Scope = "read"
	ScopeWrite Scope = "write"
)

// Actor identifies who performs an operation. Browser sessions have
// Scope == ScopeWrite and an empty TokenID/TokenName.
type Actor struct {
	UserID    string
	TokenID   string
	TokenName string
	Scope     Scope
}

// CanWrite reports whether the actor may perform writes.
func (a Actor) CanWrite() bool { return a.Scope == ScopeWrite }

// Via is the created_via value recorded on entries: the token name, or "web".
func (a Actor) Via() string {
	if a.TokenName != "" {
		return a.TokenName
	}
	return "web"
}

// requireWrite is the first check of every write: read-scope tokens are refused
// before anything else happens.
func (a Actor) requireWrite() error {
	if !a.CanWrite() {
		return NewError(Forbidden, "this API token has read-only scope; create a token with write scope to change data")
	}
	return nil
}

// querier is satisfied by both *pgxpool.Pool and pgx.Tx.
type querier interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
}

// inTx runs fn in a transaction, committing when fn returns nil.
func (s *Service) inTx(ctx context.Context, fn func(tx pgx.Tx) error) error {
	return pgx.BeginFunc(ctx, s.pool, fn)
}

func isUniqueViolation(err error) bool {
	var pe *pgconn.PgError
	return errors.As(err, &pe) && pe.Code == "23505"
}

// randomBytes returns n cryptographically random bytes.
func randomBytes(n int) []byte {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		panic("core: crypto/rand failed: " + err.Error())
	}
	return b
}

func hashSecret(secret string) []byte {
	h := sha256.Sum256([]byte(secret))
	return h[:]
}

var base32Lower = base32.StdEncoding.WithPadding(base32.NoPadding)

func newBase64Secret(n int) string { return base64.RawURLEncoding.EncodeToString(randomBytes(n)) }

func newBase32Secret(n int) string {
	return strings.ToLower(base32Lower.EncodeToString(randomBytes(n)))
}
