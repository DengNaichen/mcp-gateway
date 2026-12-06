package catalog

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"sync"
	"sync/atomic"

	corecatalog "github.com/DengNaichen/mcp-gateway/core/catalog"
	"github.com/DengNaichen/mcp-gateway/core/registry"
)

// Service publishes immutable snapshots only after persistence succeeds. Writers
// serialize here; readers never acquire the writer mutex or a gateway lock.
type Service struct {
	mu      sync.Mutex
	current atomic.Pointer[publication]
	persist func(registry.Registry) error
}

type publication struct {
	snapshot *corecatalog.Snapshot
	revision uint64
}

func New(initial registry.Registry, persist func(registry.Registry) error) *Service {
	s := &Service{persist: persist}
	s.current.Store(&publication{snapshot: corecatalog.NewSnapshot(initial)})
	return s
}

// ReadOnly acquires the published catalog without copying it.
func (s *Service) ReadOnly() *corecatalog.Snapshot { return s.current.Load().snapshot }

// ReadOnlyVersion pairs the immutable view with its publication revision.
func (s *Service) ReadOnlyVersion() (*corecatalog.Snapshot, uint64) {
	p := s.current.Load()
	return p.snapshot, p.revision
}

// Snapshot gives callers an independent, mutable copy.
func (s *Service) Snapshot() registry.Registry { return registry.Clone(s.ReadOnly().View()) }

// Servers snapshots service configuration without copying the tool schemas.
func (s *Service) Servers() []registry.Server {
	return registry.Clone(registry.Registry{Servers: s.ReadOnly().View().Servers}).Servers
}

// Update also supports use cases whose callback persists multiple tables in one
// transaction. UpdateWithCommit uses that transaction instead of the default repo.
func (s *Service) Update(change func(registry.Registry) (registry.Registry, error)) error {
	return s.UpdateWithCommit(change, s.persist)
}
func (s *Service) UpdateWithCommit(change func(registry.Registry) (registry.Registry, error), commit func(registry.Registry) error) error {
	return s.updateWithCommit(change, commit, "")
}

func (s *Service) updateWithCommit(change func(registry.Registry) (registry.Registry, error), commit func(registry.Registry) error, cliServiceID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	published := s.current.Load()
	current := published.snapshot.View()
	next, err := change(registry.Clone(current))
	if err != nil {
		return err
	}
	if err := protectCLITools(current, next, cliServiceID); err != nil {
		return err
	}
	if commit != nil {
		// The persistence callback may use its own copy. Keep its references
		// separate from the change callback and from the published snapshot.
		next = registry.Clone(next)
		if err := commit(next); err != nil {
			return err
		}
	}
	s.current.Store(&publication{snapshot: corecatalog.NewSnapshot(next), revision: published.revision + 1})
	return nil
}

// protectCLITools covers catalog updates from all producers, including imports
// and maintenance publication. Ordinary edits can only toggle enablement.
func protectCLITools(current, next registry.Registry, cliServiceID string) error {
	controlled := map[string]bool{}
	for _, s := range current.Servers {
		if s.Kind != "cli" {
			continue
		}
		controlled[s.ID] = true
		if s.ID == cliServiceID {
			continue
		}
		i := slices.IndexFunc(next.Servers, func(candidate registry.Server) bool { return candidate.ID == s.ID })
		if i < 0 || !reflect.DeepEqual(next.Servers[i], s) {
			return invalid("CLI sources must be managed through the server endpoint")
		}
	}
	for _, s := range next.Servers {
		if s.Kind == "cli" && s.ID != cliServiceID && !controlled[s.ID] {
			return invalid("CLI sources must be registered through the server endpoint")
		}
	}
	if len(controlled) == 0 {
		return nil
	}

	protected := map[string]registry.Tool{}
	for _, t := range current.Tools {
		if t.ServerID != cliServiceID && controlled[t.ServerID] {
			protected[t.ID] = t
		}
	}
	for _, t := range next.Tools {
		old, exists := protected[t.ID]
		if !exists && (t.ServerID == cliServiceID || !controlled[t.ServerID]) {
			continue
		}
		old.Enabled = t.Enabled
		if !exists || !reflect.DeepEqual(old, t) {
			return invalid("Only enablement can be edited on controlled CLI tools")
		}
		delete(protected, t.ID)
	}
	if len(protected) != 0 {
		return invalid("Controlled CLI tools cannot be removed individually")
	}
	return nil
}

func (g *Service) SaveServer(s registry.Server, controlledTools ...registry.Tool) error {
	return g.SaveServerWithCommit(s, g.persist, controlledTools...)
}
func (g *Service) SaveServerWithCommit(s registry.Server, commit func(registry.Registry) error, controlledTools ...registry.Tool) error {
	if !registry.ValidID(s.ID) || s.Name == "" {
		return invalid("请提供合法 ID、名称及协议类型 http/mcp/cli")
	}
	if s.AutoSync && (s.Kind != "mcp" || s.Demo) {
		return invalid("仅已接入的 MCP 服务支持定期同步")
	}
	cliServiceID := ""
	switch s.Kind {
	case "mcp":
		if s.Transport == "stdio" {
			if strings.TrimSpace(s.Command) == "" {
				return invalid("stdio 服务需要填写启动命令")
			}
			break
		}
		fallthrough
	case "http":
		if s.Transport != "" && s.Transport != "http" {
			return invalid("支持的 MCP 传输为 http 或 stdio")
		}
		if err := registry.ValidateURL(s.Endpoint); err != nil {
			return err
		}
	case "cli":
		if len(controlledTools) == 0 || s.CommandSHA256 == "" {
			return invalid("CLI sources require a pinned executable and generated tools")
		}
		cliServiceID = s.ID
	default:
		return invalid("协议类型必须为 http/mcp/cli")
	}
	for _, value := range s.Headers {
		if !strings.Contains(value, "${") || !strings.Contains(value, "}") {
			return invalid("请求头的凭据请使用 ${ENV_VAR} 环境变量引用")
		}
	}
	for _, value := range s.Env {
		if !strings.Contains(value, "${") || !strings.Contains(value, "}") {
			return invalid("环境变量值请使用 ${ENV_VAR} 引用，由网关启动环境提供")
		}
	}
	return g.updateWithCommit(func(current registry.Registry) (registry.Registry, error) {
		i := slices.IndexFunc(current.Servers, func(old registry.Server) bool { return old.ID == s.ID })
		if i >= 0 {
			old := current.Servers[i]
			if (s.Kind == "cli" || old.Kind == "cli") && s.Kind != old.Kind {
				return registry.Registry{}, invalid("Delete the existing source before changing its protocol to or from CLI")
			}
			s.Demo = old.Demo
			current.Servers[i] = s
		} else {
			current.Servers = append(current.Servers, s)
		}
		if cliServiceID != "" {
			var err error
			current.Tools, err = replaceCLITools(current.Tools, s.ID, controlledTools)
			if err != nil {
				return registry.Registry{}, err
			}
		}
		return current, nil
	}, commit, cliServiceID)
}

func replaceCLITools(current []registry.Tool, serverID string, generated []registry.Tool) ([]registry.Tool, error) {
	enabled := map[string]bool{}
	occupied := map[string]bool{}
	for _, t := range current {
		if t.ServerID == serverID {
			enabled[t.ID] = t.Enabled
		} else {
			occupied[t.ID] = true
		}
	}
	out := slices.DeleteFunc(current, func(t registry.Tool) bool { return t.ServerID == serverID })
	for _, t := range generated {
		if !registry.ValidID(t.ID) || t.ServerID != serverID || occupied[t.ID] {
			return nil, invalid("Invalid or conflicting controlled CLI tool ID")
		}
		occupied[t.ID] = true
		t.Enabled = enabled[t.ID]
		out = append(out, t)
	}
	return out, nil
}

func (g *Service) DeleteServer(id string) error {
	return g.DeleteServerWithCommit(id, g.persist)
}
func (g *Service) DeleteServerWithCommit(id string, commit func(registry.Registry) error) error {
	return g.updateWithCommit(func(r registry.Registry) (registry.Registry, error) {
		r.Servers = slices.DeleteFunc(r.Servers, func(s registry.Server) bool { return s.ID == id })
		r.Tools = slices.DeleteFunc(r.Tools, func(t registry.Tool) bool { return t.ServerID == id })
		return r, nil
	}, commit, id)
}

func (g *Service) SaveTool(t registry.Tool) error { return g.SaveToolWithCommit(t, g.persist) }
func (g *Service) SaveToolWithCommit(t registry.Tool, commit func(registry.Registry) error) error {
	if err := registry.ValidateMapping(t); err != nil {
		return err
	}
	if !registry.ValidID(t.ID) || t.Name == "" || t.Description == "" {
		return invalid("工具需要合法 ID、名称和描述")
	}
	if _, err := registry.CompileSchema(t.InputSchema); err != nil {
		return &registry.ValidationError{Message: "input_schema 无效", Cause: err}
	}
	return g.UpdateWithCommit(func(current registry.Registry) (registry.Registry, error) {
		i := slices.IndexFunc(current.Servers, func(s registry.Server) bool { return s.ID == t.ServerID })
		if i < 0 {
			return registry.Registry{}, invalid("server_id 不存在")
		}
		if current.Servers[i].Kind == "cli" {
			return registry.Registry{}, invalid("Use the server tool enablement endpoint for controlled CLI tools")
		}
		if _, err := json.Marshal(t); err != nil {
			return registry.Registry{}, fmt.Errorf("encode tool: %w", err)
		}
		r := registry.Registry{Servers: current.Servers, Tools: slices.Clone(current.Tools)}
		i = slices.IndexFunc(r.Tools, func(old registry.Tool) bool { return old.ID == t.ID })
		if i >= 0 {
			t.Defaults = r.Tools[i].Defaults
			r.Tools[i] = t
		} else {
			r.Tools = append(r.Tools, t)
		}
		return r, nil
	}, commit)
}

func invalid(message string) error { return &registry.ValidationError{Message: message} }
