package secrets

import (
	"iter"
	"maps"
	"os"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
)

// Store caches secrets and optionally persists them to a secure backend.
// The zero value is ready to use.
type Store struct {
	mu      sync.RWMutex
	values  map[string]string
	backend Backend
	// dirty is set when a rollback failed to restore values in the backend.
	dirty bool
	audit atomic.Pointer[auditSnapshot]
}

func (s *Store) Lookup(key string) string {
	if v := s.Get(key); v != "" {
		return v
	}
	return os.Getenv(key)
}
func (s *Store) Expand(value string) string { return os.Expand(value, s.Lookup) }
func (s *Store) Set(key, value string) {
	if s == nil || strings.TrimSpace(key) == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.values = maps.Clone(s.values)
	defer func() { s.audit.Store(&auditSnapshot{current: s.values}) }()
	if s.values == nil {
		s.values = map[string]string{}
	}
	if value == "" {
		delete(s.values, key)
	} else {
		s.values[key] = value
	}
}

// Get reads the loaded credential cache without consulting process environment.
func (s *Store) Get(key string) string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.values[key]
}

var envName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// ValidEnvName recognizes the environment variable names used by runtime secrets.
func ValidEnvName(name string) bool { return envName.MatchString(name) }

// Published maps are immutable. Audit must never acquire the credential lock
// inside a SQL transaction (credential writers acquire those locks in reverse).
type auditSnapshot struct{ current, pending map[string]string }

func (s *Store) AuditSecrets() iter.Seq2[string, string] {
	snapshot := s.audit.Load()
	return func(yield func(string, string) bool) {
		if snapshot == nil {
			return
		}
		for _, m := range []map[string]string{snapshot.current, snapshot.pending} {
			for k, v := range m {
				if !yield(k, v) {
					return
				}
			}
		}
	}
}
