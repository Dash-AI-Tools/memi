package core

import (
	"errors"
	"fmt"
	"net/http"
	"testing"
)

func TestErrorKindsAndStatus(t *testing.T) {
	tests := []struct {
		kind   Kind
		status int
	}{
		{NotFound, 404}, {Forbidden, 403}, {Validation, 422}, {Conflict, 409},
		{Unauthorized, 401}, {TooLarge, 413}, {RateLimited, 429}, {Unavailable, 503},
	}
	for _, tt := range tests {
		err := fmt.Errorf("wrapped: %w", NewError(tt.kind, "boom %d", 1))
		if !IsKind(err, tt.kind) {
			t.Errorf("IsKind(%s) false", tt.kind)
		}
		if got := HTTPStatus(err); got != tt.status {
			t.Errorf("%s: status %d want %d", tt.kind, got, tt.status)
		}
	}
	if HTTPStatus(errors.New("x")) != http.StatusInternalServerError {
		t.Error("plain errors must map to 500")
	}
	if IsKind(nil, NotFound) {
		t.Error("nil is no kind")
	}
	e := NewValidation("bad input", map[string]string{"b": "two", "a": "one"})
	if e.Error() != "bad input (a: one; b: two)" {
		t.Errorf("got %q", e.Error())
	}
}

func TestValidUUID(t *testing.T) {
	good := []string{"3f2504e0-4f89-11d3-9a0c-0305e82c3301", "3F2504E0-4F89-11D3-9A0C-0305E82C3301"}
	bad := []string{"", "abc", "3f2504e0-4f89-11d3-9a0c-0305e82c330", "3f2504e04f8911d39a0c0305e82c33011111", "zf2504e0-4f89-11d3-9a0c-0305e82c3301", "'; drop table users;--"}
	for _, s := range good {
		if !ValidUUID(s) {
			t.Errorf("%q should be valid", s)
		}
	}
	for _, s := range bad {
		if ValidUUID(s) {
			t.Errorf("%q should be invalid", s)
		}
	}
}
