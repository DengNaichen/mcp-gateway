package secrets

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"
)

type testBackend struct {
	data []byte
	fail bool
}

func (b *testBackend) Load() ([]byte, error) { return bytes.Clone(b.data), nil }
func (b *testBackend) Save(data []byte) error {
	if b.fail {
		return errors.New("keychain unavailable")
	}
	b.data = bytes.Clone(data)
	return nil
}
func TestPersistRestoreAndRollback(t *testing.T) {
	b := &testBackend{}
	s, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Update(map[string]string{"model/a": "saved-key"}, nil); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(b)
	if err != nil || reopened.Get("model/a") != "saved-key" {
		t.Fatal("credential not restored", err)
	}
	b.fail = true
	if err = s.Update(map[string]string{"model/a": "replacement"}, nil); err == nil {
		t.Fatal("write failure hidden")
	}
	if s.Get("model/a") != "saved-key" {
		t.Fatal("failed save published")
	}
	b.fail = false
	if err = s.Update(map[string]string{"model/a": "replacement"}, func() error { return errors.New("db failed") }); err == nil {
		t.Fatal("commit failure hidden")
	}
	reopened, err = Open(b)
	if err != nil || reopened.Get("model/a") != "saved-key" {
		t.Fatal("rollback lost credential", err)
	}
	if err = s.Update(map[string]string{"model/a": ""}, nil); err != nil {
		t.Fatal(err)
	}
	reopened, err = Open(b)
	if err != nil || reopened.Get("model/a") != "" {
		t.Fatal("deleted credential restored", err)
	}
}

// UpdateKeys lists the stored keys while it holds the write lock: a write that
// arrives after the listing waits, so it is neither missed nor lost.
func TestUpdateKeysListsKeysInsideTheWriteLock(t *testing.T) {
	s := &Store{}
	if err := s.Update(map[string]string{"server/a/OLD": "1", "server/b/KEEP": "2"}, nil); err != nil {
		t.Fatal(err)
	}
	listed, release := make(chan struct{}), make(chan struct{})
	pruned := make(chan error, 1)
	go func() {
		pruned <- s.UpdateKeys(func(keys []string) (map[string]string, error) {
			close(listed)
			<-release
			changes := map[string]string{}
			for _, key := range keys {
				if strings.HasPrefix(key, "server/a/") {
					changes[key] = ""
				}
			}
			return changes, nil
		}, nil)
	}()
	<-listed
	added := make(chan error, 1)
	go func() { added <- s.Update(map[string]string{"server/a/NEW": "3"}, nil) }()
	select {
	case err := <-added:
		t.Fatalf("a write landed between listing the keys and changing them (err=%v)", err)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := errors.Join(<-pruned, <-added); err != nil {
		t.Fatal(err)
	}
	if s.Get("server/a/OLD") != "" || s.Get("server/a/NEW") != "3" || s.Get("server/b/KEEP") != "2" {
		t.Fatalf("stored keys after the prune and the later write: %v", s.Prefix("server/"))
	}

	// A failing plan changes nothing and skips the commit.
	planErr := errors.New("stop")
	err := s.UpdateKeys(func([]string) (map[string]string, error) { return map[string]string{"server/b/KEEP": ""}, planErr },
		func() error { t.Error("commit ran after a failed plan"); return nil })
	if !errors.Is(err, planErr) || s.Get("server/b/KEEP") != "2" {
		t.Fatalf("failed plan: err=%v", err)
	}
}

type flakyBackend struct {
	data     []byte
	failNext int
}

func (b *flakyBackend) Load() ([]byte, error) { return bytes.Clone(b.data), nil }
func (b *flakyBackend) Save(data []byte) error {
	if b.failNext > 0 {
		b.failNext--
		return errors.New("keychain unavailable")
	}
	b.data = bytes.Clone(data)
	return nil
}

// When restoring after a failed commit also fails, the backend holds values the
// configuration never adopted. The next write, even an empty one, repairs it.
func TestUpdateKeysRepairsAFailedRollback(t *testing.T) {
	b := &flakyBackend{}
	s, err := Open(b)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.Update(map[string]string{"server/a/TOKEN": "test-only-old"}, nil); err != nil {
		t.Fatal(err)
	}
	err = s.UpdateKeys(func([]string) (map[string]string, error) {
		b.failNext = 0
		return map[string]string{"server/a/TOKEN": ""}, nil
	}, func() error {
		b.failNext = 1 // the rollback write fails
		return errors.New("db failed")
	})
	if err == nil || !strings.Contains(err.Error(), "恢复凭据失败") {
		t.Fatalf("rollback failure hidden: %v", err)
	}
	if s.Get("server/a/TOKEN") != "test-only-old" {
		t.Fatal("uncommitted change published")
	}
	if err = s.Update(nil, nil); err != nil {
		t.Fatal(err)
	}
	reopened, err := Open(b)
	if err != nil || reopened.Get("server/a/TOKEN") != "test-only-old" {
		t.Fatal("backend not repaired after a failed rollback", err)
	}
}
