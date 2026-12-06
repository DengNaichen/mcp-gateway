package gateway

import (
	"crypto/sha256"
	"fmt"
	"strings"
	"sync"

	"github.com/DengNaichen/mcp-gateway/core/catalog"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/store"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

type connectionChecks struct {
	mu       sync.RWMutex
	items    map[string]store.Check[ConnectionCheck]
	revision uint64
}

func (c *connectionChecks) lookup(id, fingerprint string) *ConnectionCheck {
	stored, ok := c.items[id]
	if !ok {
		return nil
	}
	check := stored.Value
	check.Stale = stored.Fingerprint != fingerprint
	return &check
}

func modelCheckID(fingerprint string) string { return "model:" + fingerprint }

func (c *connectionChecks) model(fingerprint string) *ConnectionCheck {
	if check := c.lookup(modelCheckID(fingerprint), fingerprint); check != nil {
		return check
	}
	// Only a matching pre-migration singleton may stand in for the active model.
	if legacy := c.lookup("model", fingerprint); legacy != nil && !legacy.Stale {
		return legacy
	}
	return nil
}

func (g *Gateway) loadModelCheck(fingerprint string) *ConnectionCheck {
	g.checks.mu.RLock()
	defer g.checks.mu.RUnlock()
	return g.checks.model(fingerprint)
}

func (g *Gateway) recordModelCheck(fingerprint string, check ConnectionCheck) error {
	return g.saveCheck(modelCheckID(fingerprint), fingerprint, check)
}

func (g *Gateway) saveCheck(id, fingerprint string, check ConnectionCheck) error {
	g.checks.mu.Lock()
	defer g.checks.mu.Unlock()
	if err := store.ConnectionChecks[ConnectionCheck](g.db).Put(id, fingerprint, check); err != nil {
		return fmt.Errorf("save connection check: %w", err)
	}
	g.checks.items[id] = store.Check[ConnectionCheck]{Fingerprint: fingerprint, Value: check}
	g.checks.revision++
	return nil
}

type readinessCache struct {
	mu           sync.Mutex
	invokes      invokeWindow
	failures     map[string]ServiceInvokeFailure
	catalog      *catalog.Snapshot
	sources      map[string]*sourceInputs
	enabledTools int
}

type sourceInputs struct {
	tools       []registry.Tool
	refs        []string
	values      [][sha256.Size]byte
	fingerprint string
}

func (s *sourceInputs) connectionFingerprint(server registry.Server, lookup func(string) string) (string, error) {
	if s.fingerprint != "" {
		matches := true
		for i, name := range s.refs {
			if sha256.Sum256([]byte(lookup(name))) != s.values[i] {
				matches = false
				break
			}
		}
		if matches {
			return s.fingerprint, nil
		}
	}
	// Bind the check to the same inputs we compared. Keep only digests
	// in the cache so it never retains a cleared or rotated credential.
	values := make(map[string]string, len(s.refs))
	for i, name := range s.refs {
		value := lookup(name)
		values[name] = value
		s.values[i] = sha256.Sum256([]byte(value))
	}
	fingerprint, err := upstream.Fingerprint(server, func(name string) string { return values[name] })
	s.fingerprint = fingerprint
	return fingerprint, err
}

func (c *readinessCache) useCatalog(snapshot *catalog.Snapshot) {
	if c.catalog == snapshot {
		return
	}
	c.catalog = snapshot
	c.failures = nil
	r := snapshot.View()
	c.sources = make(map[string]*sourceInputs, len(r.Servers))
	for _, s := range r.Servers {
		refs := serverReferences(s)
		c.sources[s.ID] = &sourceInputs{refs: refs, values: make([][sha256.Size]byte, len(refs))}
	}
	c.enabledTools = 0
	for _, t := range r.Tools {
		if s, ok := snapshot.Server(t.ServerID); ok {
			c.sources[s.ID].tools = append(c.sources[s.ID].tools, t)
			if t.Enabled && s.Enabled && !s.Demo {
				c.enabledTools++
			}
		}
	}
}

type readinessActivity struct {
	store.ActivityRepository
	cache *readinessCache
}

func (r readinessActivity) Insert(row store.ActivityRow) error {
	if err := r.ActivityRepository.Insert(row); err != nil {
		return err
	}
	if row.Kind == "invoke" {
		out := parseInvoke(row)
		r.cache.mu.Lock()
		r.cache.invokes.add(out)
		r.cache.failures = nil
		r.cache.mu.Unlock()
	}
	return nil
}

func (g *Gateway) loadReadiness(repo store.ActivityRepository) error {
	checks, err := store.ConnectionChecks[ConnectionCheck](g.db).List()
	if err != nil {
		return fmt.Errorf("load connection checks: %w", err)
	}
	g.checks.items = checks
	rows, err := repo.Find(store.ActivityFilter{Kind: "invoke", Limit: readinessInvokeLimit})
	if err != nil {
		return err
	}
	g.readiness.invokes.latest = make(map[invokeKey]invokeOutcome)
	for _, row := range rows {
		g.readiness.invokes.add(parseInvoke(row))
	}
	return nil
}

func (g *Gateway) Setup() (SetupStatus, error) {
	_, setup, err := g.SetupSnapshot()
	return setup, err
}

// SetupSnapshot pairs readiness with its immutable registry view.
func (g *Gateway) SetupSnapshot() (registry.Registry, SetupStatus, error) {
	snapshot := g.registry.ReadOnly()
	setup, _, err := g.SetupForCatalog(snapshot)
	return snapshot.View(), setup, err
}

// SetupForCatalog evaluates readiness against the caller's catalog view and
// returns the revision of the connection checks used in the result.
func (g *Gateway) SetupForCatalog(snapshot *catalog.Snapshot) (SetupStatus, uint64, error) {
	cache := &g.readiness
	cache.mu.Lock()
	defer cache.mu.Unlock()
	g.checks.mu.RLock()
	defer g.checks.mu.RUnlock()

	cache.useCatalog(snapshot)
	if cache.failures == nil {
		cache.failures = cache.invokes.failures(snapshot)
	}
	r := snapshot.View()
	out := SetupStatus{
		SourceChecks:     make(map[string]ConnectionCheck),
		SourceReadiness:  make(map[string]ServiceReadiness, len(r.Servers)),
		EnabledTools:     cache.enabledTools,
		ToolsReady:       cache.enabledTools > 0,
		AgentLastRequest: g.activity.LatestAgent(),
	}
	for _, s := range r.Servers {
		inputs := cache.sources[s.ID]
		if s.Demo {
			out.SourceReadiness[s.ID] = evaluateServiceReadiness(s, inputs.tools, nil, ServerCredentialInfo{}, nil)
			continue
		}
		out.Sources++
		var check *ConnectionCheck
		id := "source:" + s.ID
		if _, exists := g.checks.items[id]; exists {
			fingerprint, err := inputs.connectionFingerprint(s, g.serverLookup(s))
			if err != nil {
				return out, 0, err
			}
			check = g.checks.lookup(id, fingerprint)
			out.SourceChecks[s.ID] = *check
		}
		var failure *ServiceInvokeFailure
		if f, ok := cache.failures[s.ID]; ok {
			failure = &f
		}
		out.SourceReadiness[s.ID] = evaluateServiceReadiness(s, inputs.tools, check, g.readinessCredentials(s, inputs.refs), failure)
	}
	settings, key := g.model.RuntimeConfig()
	out.ModelConfigured = strings.TrimSpace(settings.Model) != ""
	if g.routing.Local {
		out.ModelReady = out.ToolsReady
	} else {
		fingerprint, err := modelConnectionFingerprint(settings, key)
		if err != nil {
			return out, 0, err
		}
		out.ModelCheck = g.checks.model(fingerprint)
		out.ModelReady = out.ModelCheck != nil && out.ModelCheck.Status == "success" && !out.ModelCheck.Stale && out.ToolsReady
	}
	return out, g.checks.revision, nil
}
