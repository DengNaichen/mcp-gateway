package remote

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/fault"

	"github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const mcpIdleTimeout = time.Minute

// MCPPool owns Streamable HTTP sessions. Its zero value is ready to use.
type MCPPool struct {
	MaxSessions int
	active      int
	mu          sync.Mutex
	entries     map[mcpPoolKey]*mcpPoolEntry
	generations map[string]MCPGeneration
	closing     sync.WaitGroup
	closed      bool
	idleTimeout time.Duration // zero uses mcpIdleTimeout
}

type mcpPoolKey struct{ server, principal string }

type mcpPoolEntry struct {
	fingerprint [32]byte
	ready       chan struct{}
	lifetime    context.Context
	cancel      context.CancelFunc
	session     *mcp.ClientSession
	err         error

	users int
	idle  *time.Timer
}

type MCPConnection struct {
	Base           http.RoundTripper
	Principal      string
	Generation     MCPGeneration
	Bearer         string
	OAuth          auth.OAuthHandler
	Implementation mcp.Implementation
}

// MCPGeneration separates host reconfiguration from token rotation. A
// request may refresh its bound OAuth source while keeping its config snapshot.
type MCPGeneration struct{ Config, Auth uint64 }

func (p *MCPPool) Generation(serverID string) MCPGeneration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.generations[serverID]
}

func (p *MCPPool) Open(ctx context.Context, s Server, lookup func(string) string, connection MCPConnection) (SessionHandle, error) {
	if err := ctx.Err(); err != nil {
		return SessionHandle{}, err
	}
	// Take one snapshot of every variable used by the connection. The
	// transport must send exactly the headers included in the fingerprint.
	values := make(map[string]string)
	resolve := func(key string) string {
		if value, ok := values[key]; ok {
			return value
		}
		var value string
		if lookup != nil {
			value = lookup(key)
		}
		values[key] = value
		return value
	}
	if connection.Bearer != "" && connection.OAuth == nil {
		s.Headers = maps.Clone(s.Headers)
		maps.DeleteFunc(s.Headers, func(key, _ string) bool { return strings.EqualFold(key, "Authorization") })
	}
	if err := CheckEnvironment(s, resolve); err != nil {
		return SessionHandle{}, err
	}
	raw, err := json.Marshal([]any{s, values, connection.Bearer})
	if err != nil {
		return SessionHandle{}, errors.New("encode MCP session fingerprint")
	}
	fingerprint := sha256.Sum256(raw)

	key := mcpPoolKey{s.ID, connection.Principal}
	p.mu.Lock()
	if p.closed || p.generations[s.ID] != connection.Generation {
		p.mu.Unlock()
		return SessionHandle{}, context.Canceled
	}
	entry := p.entries[key]
	start := entry == nil || entry.fingerprint != fingerprint
	if start {
		if p.MaxSessions > 0 && p.active >= p.MaxSessions {
			if entry != nil {
				p.retire(key, entry)
			}
			p.mu.Unlock()
			return SessionHandle{}, fault.NewDetailed(fault.Unavailable, "mcp_pool_full", "MCP session capacity reached", 0, nil)
		}
		p.active++
		if entry != nil {
			p.retire(key, entry)
		}
		lifetime, cancel := context.WithCancel(context.Background())
		entry = &mcpPoolEntry{fingerprint: fingerprint, ready: make(chan struct{}), lifetime: lifetime, cancel: cancel}
		if p.entries == nil {
			p.entries = make(map[mcpPoolKey]*mcpPoolEntry)
		}
		p.entries[key] = entry
		p.closing.Add(1)
	} else if entry.idle != nil {
		entry.idle.Stop()
		entry.idle = nil
	}
	entry.users++
	p.mu.Unlock()

	if start {
		go p.start(context.WithoutCancel(ctx), key, entry, s, resolve, connection)
	}

	release := sync.OnceFunc(func() { p.release(key, entry) })
	select {
	case <-ctx.Done():
		release()
		return SessionHandle{}, ctx.Err()
	case <-entry.ready:
		if entry.err != nil {
			release()
			return SessionHandle{}, entry.err
		}
		if err := entry.lifetime.Err(); err != nil {
			release()
			return SessionHandle{}, err
		}
		return SessionHandle{
			Session: entry.session, Release: release,
			ForgetClosed: func(err error) {
				if ClosedMCP(err) {
					p.remove(key, entry)
				}
			},
		}, nil
	}
}

func (p *MCPPool) start(ctx context.Context, key mcpPoolKey, entry *mcpPoolEntry, s Server, resolve func(string) string, connection MCPConnection) {
	// A stream of overlapping waiters cannot extend a non-interactive handshake.
	if connection.OAuth == nil {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, negotiationTimeout)
		defer cancel()
	}
	entry.session, entry.err = entry.connect(ctx, s, resolve, connection)
	close(entry.ready)
	if entry.err != nil {
		p.remove(key, entry)
		return
	}
	go func() {
		_ = entry.session.Wait()
		p.remove(key, entry)
	}()
}

func (e *mcpPoolEntry) connect(ctx context.Context, s Server, resolve func(string) string, connection MCPConnection) (*mcp.ClientSession, error) {
	headers, err := resolveMCPHeaders(s, resolve)
	if err != nil {
		return nil, err
	}
	if connection.Bearer != "" && connection.OAuth == nil {
		headers["Authorization"] = "Bearer " + connection.Bearer
	}
	startup, cancel := context.WithCancel(ctx)
	defer cancel()
	stop := context.AfterFunc(e.lifetime, cancel)
	defer stop()
	return connectMCP(startup, s.Endpoint, mcp.NewClient(&connection.Implementation, nil), connection.OAuth, headerTransport{
		headers: headers, lifetime: e.lifetime, base: connection.Base,
	})
}

func (p *MCPPool) release(key mcpPoolKey, entry *mcpPoolEntry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	entry.users--
	if p.entries[key] == entry && entry.users == 0 {
		select {
		case <-entry.ready:
		default:
			p.retire(key, entry)
			return
		}
		ttl := p.idleTimeout
		if ttl <= 0 {
			ttl = mcpIdleTimeout
		}
		var timer *time.Timer
		timer = time.AfterFunc(ttl, func() {
			p.mu.Lock()
			defer p.mu.Unlock()
			if p.entries[key] == entry && entry.idle == timer {
				p.retire(key, entry)
			}
		})
		entry.idle = timer
	}
}

func (p *MCPPool) remove(key mcpPoolKey, entry *mcpPoolEntry) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.entries[key] == entry {
		p.retire(key, entry)
	}
}

// retire runs with p.mu held. Closing the SDK session may wait for a request
// that initiated eviction, so wait for it outside both locks and request handlers.
func (p *MCPPool) retire(key mcpPoolKey, entry *mcpPoolEntry) {
	delete(p.entries, key)
	entry.cancel()
	if entry.idle != nil {
		entry.idle.Stop()
	}
	go func() {
		defer func() { p.mu.Lock(); p.active--; p.mu.Unlock(); p.closing.Done() }()
		<-entry.ready
		if entry.session != nil {
			if err := entry.session.Close(); err != nil {
				slog.Debug("close remote MCP session", "server", key.server, "error", err)
			}
		}
	}()
}

func (p *MCPPool) Invalidate(serverID string) { p.invalidate(serverID, false) }

func (p *MCPPool) InvalidateAuth(serverID string) { p.invalidate(serverID, true) }

func (p *MCPPool) invalidate(serverID string, auth bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.generations == nil {
		p.generations = make(map[string]MCPGeneration)
	}
	version := p.generations[serverID]
	if auth {
		version.Auth++
	} else {
		version.Config++
	}
	p.generations[serverID] = version
	for key, entry := range p.entries {
		if key.server == serverID {
			p.retire(key, entry)
		}
	}
}

func (p *MCPPool) Close() {
	p.mu.Lock()
	p.closed = true
	for key, entry := range p.entries {
		p.retire(key, entry)
	}
	p.mu.Unlock()
	p.closing.Wait()
}
