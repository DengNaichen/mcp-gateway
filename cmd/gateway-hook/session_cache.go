package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/gofrs/flock"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

const (
	sessionTTL  = 24 * time.Hour
	maxSessions = 256
)

type cacheEntry struct {
	ETag     string `json:"etag"`
	NonEmpty bool   `json:"non_empty"`
}

func sessionCachePath(identity buildinfo.Identity, agent, sid string) string {
	sum := sha256.Sum256([]byte(identity.Channel + "\x00" + agent + "\x00" + sid))
	return filepath.Join(os.TempDir(), identity.Slug+"-hook-cache", fmt.Sprintf("%x.json", sum))
}

// Serialize only the local read/compare/write, after the HTTP request. Lock
// contention or an unavailable cache must never hold up the host, and returns
// ok=false so prompt hooks suppress output instead of re-injecting every turn.
func recordSessionCatalog(identity buildinfo.Identity, agent, sid string, next cacheEntry) (cacheEntry, bool) {
	path := sessionCachePath(identity, agent, sid)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return cacheEntry{}, false
	}
	info, err := os.Lstat(dir)
	if err != nil || !info.IsDir() || info.Mode().Perm()&0077 != 0 {
		return cacheEntry{}, false
	}
	lock := flock.New(dir, flock.SetFlag(os.O_RDONLY))
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	if ok, err := lock.TryLockContext(ctx, time.Millisecond); err != nil || !ok {
		return cacheEntry{}, false
	}
	defer func() { _ = lock.Unlock() }()
	var previous cacheEntry
	if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < sessionTTL {
		if b, err := os.ReadFile(path); err == nil { //nolint:gosec // channel directory and hashed session key
			if json.Unmarshal(b, &previous) != nil {
				previous = cacheEntry{}
			}
		}
	}
	if previous != next {
		b, _ := json.Marshal(next)
		if err := os.WriteFile(path, b, 0600); err != nil {
			return previous, false
		}
		pruneSessions(dir)
	} else {
		now := time.Now()
		_ = os.Chtimes(path, now, now)
	}
	return previous, true
}

func pruneSessions(dir string) {
	entries, _ := os.ReadDir(dir)
	var fresh []os.FileInfo
	for _, entry := range entries {
		if !strings.HasSuffix(entry.Name(), ".json") || !entry.Type().IsRegular() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if time.Since(info.ModTime()) >= sessionTTL {
			_ = os.Remove(filepath.Join(dir, info.Name()))
		} else {
			fresh = append(fresh, info)
		}
	}
	if len(fresh) <= maxSessions {
		return
	}
	slices.SortStableFunc(fresh, func(a, b os.FileInfo) int { return a.ModTime().Compare(b.ModTime()) })
	for _, info := range fresh[:len(fresh)-maxSessions] {
		_ = os.Remove(filepath.Join(dir, info.Name()))
	}
}
