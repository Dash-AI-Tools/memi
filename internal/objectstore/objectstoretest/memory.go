// Package objectstoretest provides an in-memory object store for tests.
package objectstoretest

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"sync"
)

// ErrDown is returned by every call while the store is down.
var ErrDown = errors.New("dial tcp: connection refused")

// Memory is an in-memory object store that can be switched off to simulate
// an outage. It satisfies core.ObjectStore.
type Memory struct {
	mu      sync.Mutex
	objects map[string][]byte
	down    bool
	gets    int
}

// New returns an empty, available store.
func New() *Memory { return &Memory{objects: map[string][]byte{}} }

// Put stores a copy of data.
func (m *Memory) Put(_ context.Context, key, _ string, data []byte) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down {
		return ErrDown
	}
	m.objects[key] = append([]byte(nil), data...)
	return nil
}

// Get returns the object or an error wrapping fs.ErrNotExist.
func (m *Memory) Get(_ context.Context, key string) (io.ReadCloser, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gets++
	if m.down {
		return nil, ErrDown
	}
	b, ok := m.objects[key]
	if !ok {
		return nil, fmt.Errorf("%w: %s", fs.ErrNotExist, key)
	}
	return io.NopCloser(bytes.NewReader(b)), nil
}

// Delete removes the object; a missing object is not an error.
func (m *Memory) Delete(_ context.Context, key string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.down {
		return ErrDown
	}
	delete(m.objects, key)
	return nil
}

// SetDown switches the simulated outage on or off.
func (m *Memory) SetDown(down bool) { m.mu.Lock(); m.down = down; m.mu.Unlock() }

// Len returns the number of stored objects.
func (m *Memory) Len() int { m.mu.Lock(); defer m.mu.Unlock(); return len(m.objects) }

// Gets returns how many Get calls were made.
func (m *Memory) Gets() int { m.mu.Lock(); defer m.mu.Unlock(); return m.gets }

// Has reports whether key is stored.
func (m *Memory) Has(key string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	_, ok := m.objects[key]
	return ok
}

// Lose drops an object behind the application's back.
func (m *Memory) Lose(key string) { m.mu.Lock(); delete(m.objects, key); m.mu.Unlock() }
