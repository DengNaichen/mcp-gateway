package workspace

import (
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// Success markers are written only by Gateway after verifying hook provenance.
// Each install has its own marker: late events cannot mark a newer install done.
func hookSuccessPath(dir, agent, installationID string) string {
	sum := sha256.Sum256([]byte(agent + "\x00" + installationID))
	return filepath.Join(dir, "hook-success", fmt.Sprintf("%x", sum))
}

type hookInstall struct {
	dir, id string
}

// Remember confirmed installations while limiting process-local state.
const maxHookSuccessEntries = 512

var (
	hookSuccessMu    sync.Mutex
	hookSuccessCache = make(map[hookInstall]struct{})
)

func RecordHookSuccess(dir, agent, installationID string) error {
	if dir == "" || agent != "codex" || installationID == "" {
		return nil
	}
	hookSuccessMu.Lock()
	defer hookSuccessMu.Unlock()
	install := hookInstall{dir: dir, id: installationID}
	if _, confirmed := hookSuccessCache[install]; confirmed {
		return nil
	}

	if !HookSucceeded(dir, agent, installationID) {
		path := hookSuccessPath(dir, agent, installationID)
		if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		if err := os.WriteFile(path, []byte("verified\n"), 0600); err != nil {
			return err
		}
	}
	if len(hookSuccessCache) >= maxHookSuccessEntries {
		clear(hookSuccessCache)
	}
	hookSuccessCache[install] = struct{}{}
	return nil
}

func HookSucceeded(dir, agent, installationID string) bool {
	if dir == "" || agent != "codex" || installationID == "" {
		return false
	}
	raw, err := os.ReadFile(hookSuccessPath(dir, agent, installationID))
	return err == nil && string(raw) == "verified\n"
}
