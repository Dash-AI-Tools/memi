// Package core is Memi's domain layer. It owns validation and authorization;
// the MCP, REST and web packages are thin adapters over it.
package core

import (
	"errors"
	"fmt"
	"net/http"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// Kind classifies a domain error so adapters can map it to a transport
// representation (HTTP status, MCP isError result, form message).
type Kind string

// Error kinds.
const (
	NotFound     Kind = "not_found"
	Forbidden    Kind = "forbidden"
	Validation   Kind = "validation"
	Conflict     Kind = "conflict"
	Unauthorized Kind = "unauthorized"
	TooLarge     Kind = "too_large"
	RateLimited  Kind = "rate_limited"
	Unavailable  Kind = "unavailable" // a dependency (file storage) is down; retry later
)

// Error is the only error type adapters need to special-case. Messages are
// written so that an AI agent or a person can act on them.
type Error struct {
	Kind    Kind              `json:"kind"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"` // field key -> problem
}

// Error implements the error interface.
func (e *Error) Error() string {
	if len(e.Fields) == 0 {
		return e.Message
	}
	keys := make([]string, 0, len(e.Fields))
	for k := range e.Fields {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		parts = append(parts, k+": "+e.Fields[k])
	}
	return e.Message + " (" + strings.Join(parts, "; ") + ")"
}

// NewError builds an *Error of the given kind.
func NewError(kind Kind, format string, args ...any) *Error {
	return &Error{Kind: kind, Message: fmt.Sprintf(format, args...)}
}

// NewValidation builds a Validation error with per-field problems.
func NewValidation(message string, fields map[string]string) *Error {
	return &Error{Kind: Validation, Message: message, Fields: fields}
}

// AsError returns the *Error inside err, if any. A PostgreSQL data exception
// (SQLSTATE class 22: NUL bytes, invalid UTF-8, out-of-range or malformed
// values) is caused by what the caller sent, so it is reported as a
// Validation error instead of an internal failure.
func AsError(err error) (*Error, bool) {
	var e *Error
	if errors.As(err, &e) {
		return e, true
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) && strings.HasPrefix(pe.Code, "22") {
		return NewValidation("a value in the request cannot be stored: "+pe.Message+
			"; text must be valid UTF-8 without NUL characters", map[string]string{"request": pe.Message}), true
	}
	return nil, false
}

// IsKind reports whether err is a core *Error of the given kind.
func IsKind(err error, kind Kind) bool {
	e, ok := AsError(err)
	return ok && e.Kind == kind
}

// HTTPStatus maps an error to the HTTP status adapters should answer with.
// Non-core errors map to 500.
func HTTPStatus(err error) int {
	e, ok := AsError(err)
	if !ok {
		return http.StatusInternalServerError
	}
	switch e.Kind {
	case NotFound:
		return http.StatusNotFound
	case Forbidden:
		return http.StatusForbidden
	case Validation:
		return http.StatusUnprocessableEntity
	case Conflict:
		return http.StatusConflict
	case Unauthorized:
		return http.StatusUnauthorized
	case TooLarge:
		return http.StatusRequestEntityTooLarge
	case RateLimited:
		return http.StatusTooManyRequests
	case Unavailable:
		return http.StatusServiceUnavailable
	}
	return http.StatusInternalServerError
}

// ValidUUID reports whether s is a canonical 36-character UUID. Every id
// that arrives from outside must pass this before reaching SQL; a malformed
// id is treated as "not found".
func ValidUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}
