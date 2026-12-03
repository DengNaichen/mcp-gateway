package secrets

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"slices"
)

// Error is a safe, actionable credential-store failure for the control plane.
type Error struct{ Message string }

func (e *Error) Error() string { return e.Message }

// Backend stores one encrypted credential collection per instance namespace.
// Implementations must never include secret values in errors.
type Backend interface {
	Load() ([]byte, error)
	Save([]byte) error
}

func Open(backend Backend) (*Store, error) {
	s := &Store{backend: backend}
	if backend == nil {
		return s, nil
	}
	data, err := backend.Load()
	if err != nil {
		var se *Error
		if errors.As(err, &se) {
			return nil, se
		}
		return nil, &Error{Message: "无法读取系统钥匙串凭据，请解锁登录钥匙串并允许 MCP Gateway 访问"}
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &s.values); err != nil {
			return nil, errors.New("无法读取已保存的凭据，请检查系统钥匙串")
		}
	}
	s.audit.Store(&auditSnapshot{current: s.values})
	return s, nil
}

// Update persists credentials before committing configuration, then publishes
// the new in-memory snapshot. A failed configuration write restores credentials.
func (s *Store) Update(changes map[string]string, commit func() error) error {
	return s.UpdateKeys(func([]string) (map[string]string, error) { return changes, nil }, commit)
}

// UpdateKeys is Update for changes that depend on which keys are stored, such
// as removing every key under a prefix. plan receives the stored key names
// while the write lock is held, so no other write can add a key between the
// enumeration and the change. Values never leave Store.
func (s *Store) UpdateKeys(plan func(keys []string) (map[string]string, error), commit func() error) error {
	return s.UpdateKeysWithCommit(plan, func(_ KeyChanges) error {
		if commit == nil {
			return nil
		}
		return commit()
	})
}

type KeyChanges struct{ Set, Cleared []string }

// UpdateKeysWithCommit passes only the sorted names whose stored values
// actually changed to the configuration commit while holding the write lock.
func (s *Store) UpdateKeysWithCommit(plan func([]string) (map[string]string, error), commit func(KeyChanges) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	changes, err := plan(slices.Collect(maps.Keys(s.values)))
	if err != nil {
		return err
	}
	next := maps.Clone(s.values)
	if next == nil {
		next = map[string]string{}
	}
	var changed KeyChanges
	for k, v := range changes {
		if s.values[k] != v {
			if v == "" {
				changed.Cleared = append(changed.Cleared, k)
			} else {
				changed.Set = append(changed.Set, k)
			}
		}
		if v == "" {
			delete(next, k)
		} else {
			next[k] = v
		}
	}
	// A failed rollback left the backend ahead of the published snapshot;
	// persist even an empty change so the next write repairs it.
	write := len(changes) > 0 || s.dirty
	if write {
		if err := s.persist(next); err != nil {
			return err
		}
	}
	s.audit.Store(&auditSnapshot{current: s.values, pending: maps.Clone(changes)})
	defer func() { s.audit.Store(&auditSnapshot{current: s.values}) }()
	if commit != nil {
		slices.Sort(changed.Set)
		slices.Sort(changed.Cleared)
		if err := commit(changed); err != nil {
			if write {
				if rollbackErr := s.persist(s.values); rollbackErr != nil {
					s.dirty = true
					return errors.Join(err, fmt.Errorf("恢复凭据失败: %w", rollbackErr))
				}
				s.dirty = false
			}
			return err
		}
	}
	if write {
		s.dirty = false
	}
	s.values = next
	return nil
}

func (s *Store) persist(values map[string]string) error {
	if s.backend == nil {
		return nil
	}
	data, err := json.Marshal(values)
	if err != nil {
		return errors.New("无法编码凭据")
	}
	if err := s.backend.Save(data); err != nil {
		var se *Error
		if errors.As(err, &se) {
			return se
		}
		return &Error{Message: "无法保存凭据，请解锁系统钥匙串并允许 MCP Gateway 访问后重试"}
	}
	return nil
}

// Prefix returns only key names, for lifecycle cleanup. Values never leave Store.
func (s *Store) Prefix(prefix string) []string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var keys []string
	for key := range s.values {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			keys = append(keys, key)
		}
	}
	return keys
}

func (s *Store) Persistent() bool { return s.backend != nil }
