package gateway

import (
	"context"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/DengNaichen/mcp-gateway/core/approval"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/catalog"
	"github.com/DengNaichen/mcp-gateway/internal/cliexec"
	"github.com/DengNaichen/mcp-gateway/internal/market"
	"github.com/DengNaichen/mcp-gateway/internal/secrets"
	"github.com/DengNaichen/mcp-gateway/internal/store"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
)

func credentialPrefix(id string) string { return "server/" + id + "/" }

func serverReferences(s registry.Server) []string {
	found := map[string]bool{}
	for _, values := range []map[string]string{s.Headers, s.Env} {
		for _, value := range values {
			os.Expand(value, func(name string) string { found[name] = true; return "" })
		}
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func serverProcessEnv(key string) string {
	if strings.HasPrefix(strings.ToUpper(key), "GATEWAY_") {
		return ""
	}
	return os.Getenv(key)
}

func (g *Gateway) lookupServerSecretOnly(id, key string) string {
	return g.credentials.Get(credentialPrefix(id) + key)
}

func (g *Gateway) lookupServerEnv(id, key string) string {
	if value := serverProcessEnv(key); value != "" {
		return value
	}
	return g.lookupServerSecretOnly(id, key)
}
func (g *Gateway) serverLookup(s registry.Server) func(string) string {
	if s.Kind == "cli" {
		return func(key string) string { return g.lookupServerSecretOnly(s.ID, key) }
	}
	return func(key string) string { return g.lookupServerEnv(s.ID, key) }
}

// SaveServer also removes credentials no longer referenced by the configuration.
func (g *Gateway) SaveServer(s registry.Server) error {
	return g.saveServerCredentials(s, nil)
}

func (g *Gateway) saveServerCredentials(s registry.Server, values map[string]string) error {
	_, err := g.saveServer(s, values, nil)
	return err
}

// SaveServerDefinition returns the configuration with its resolved CLI pin.
func (g *Gateway) SaveServerDefinition(s registry.Server) (SavedServer, error) {
	return g.saveServer(s, nil, nil)
}

// SavedServer is a saved definition and what the save cleared because it
// changed the server's upstream target. Only credential names are reported.
type SavedServer struct {
	Server             registry.Server
	ClearedCredentials []string
	OAuthCleared       bool
}

func (g *Gateway) saveServer(s registry.Server, values map[string]string, update *ServerPatch) (SavedServer, error) {
	g.publicationConfigMu.Lock()
	var join func()
	defer func() {
		g.publicationConfigMu.Unlock()
		if join != nil {
			join()
		}
	}()
	previous, _ := g.oauthServer(s.ID)
	prune := true
	if update != nil {
		if previous.ID == "" {
			return SavedServer{}, ServerNotFound()
		}
		s = update.apply(previous)
		prune = update.Headers != nil || update.Env != nil
		if update.Credentials != nil {
			values = *update.Credentials
		}
	}
	prune = catalog.ApplyBuiltinAuth(&s) || prune
	var tools []registry.Tool
	if s.Kind == "cli" {
		var err error
		s, err = cliexec.Pin(s, previous.CommandSHA256)
		if err != nil {
			return SavedServer{}, err
		}
		tools = cliexec.Tools(s.ID)
	}
	refs := serverReferences(s)
	for name := range values {
		if !secrets.ValidEnvName(name) || !slices.Contains(refs, name) {
			return SavedServer{}, invalid("凭据名称必须对应此服务引用的环境变量")
		}
	}
	saved, cancel, err := g.commitServer(previous, s, values, prune, func(persist func(registry.Registry) error) error {
		return g.registry.SaveServerWithCommit(s, persist, tools...)
	})
	join = cancel
	return saved, err
}

// commitServer commits a server definition together with the credential
// changes it implies, inside one credential write: either both land or
// neither does. The caller holds publicationConfigMu; it calls the returned
// function after releasing it, to join OAuth attempt cleanup.
//
// values are credentials supplied with this save. prune removes saved
// credentials the new definition no longer references.
//
// When the upstream target changes (approval.TargetFingerprint), every saved
// credential of the server that this save does not supply again is cleared,
// together with its OAuth session: a secret entered for one target is never
// sent to another. The server then reports those credentials as missing.
func (g *Gateway) commitServer(previous, next registry.Server, values map[string]string, prune bool, commit func(persist func(registry.Registry) error) error) (SavedServer, func(), error) {
	retarget := previous.ID != "" && approval.TargetFingerprint(previous, resolveCommand) != approval.TargetFingerprint(next, resolveCommand)
	refs := serverReferences(next)
	prefix, oauthPrefix := credentialPrefix(next.ID), "oauth/"+next.ID+"/"
	out := SavedServer{Server: next}
	// The stored keys are listed inside the credential write lock. A credential
	// saved for a reference this change removes is then either already stored
	// and pruned here, or rejected afterwards against the new configuration; it
	// cannot survive unreferenced and come back when the reference returns.
	plan := func(stored []string) (map[string]string, error) {
		out.ClearedCredentials, out.OAuthCleared = nil, false
		changes := map[string]string{}
		for name, value := range values {
			changes[prefix+name] = value
		}
		for _, key := range stored {
			if name, ok := strings.CutPrefix(key, prefix); ok {
				_, supplied := values[name]
				switch {
				case retarget && !supplied:
					changes[key] = ""
					out.ClearedCredentials = append(out.ClearedCredentials, name)
				case prune && !slices.Contains(refs, name):
					changes[key] = ""
				}
			} else if retarget && strings.HasPrefix(key, oauthPrefix) {
				changes[key] = ""
				out.OAuthCleared = true
			}
		}
		sort.Strings(out.ClearedCredentials)
		return changes, nil
	}
	write := func(pendingLogin bool) error {
		return g.credentials.UpdateKeysWithCommit(plan, func(keys secrets.KeyChanges) error {
			extra := append(credentialChanges(next.ID, keys, pendingLogin), store.ConfigChange{Object: "server", ID: next.ID, Operation: "update"})
			return commit(func(r registry.Registry) error { return g.persistRegistry(r, extra) })
		})
	}
	var join func()
	var err error
	if previous.ID != "" && (retarget || previous.OAuth != next.OAuth) {
		// Exclude the pending login's token writer until the new target and its
		// audit commit. A failed write leaves the original login usable.
		join, err = g.upstream.CancelOAuthAfter(next.ID, retarget, write)
	} else {
		err = write(false)
	}
	if err != nil {
		return SavedServer{}, join, err
	}
	if previous.ID != "" && (previous.Kind == "mcp" || next.Kind == "mcp") {
		g.invalidateMCP(next.ID)
	}
	return out, join, nil
}

func credentialChanges(id string, keys secrets.KeyChanges, pendingLogin bool) []store.ConfigChange {
	var changes []store.ConfigChange
	for _, group := range []struct {
		op   string
		keys []string
	}{{"update", keys.Set}, {"delete", keys.Cleared}} {
		var names []string
		oauth := false
		for _, key := range group.keys {
			if name, ok := strings.CutPrefix(key, credentialPrefix(id)); ok {
				names = append(names, name)
			} else if strings.HasPrefix(key, "oauth/"+id+"/") {
				oauth = true
			}
		}
		if len(names) > 0 {
			changes = append(changes, store.ConfigChange{Object: "server_credentials", ID: id, Operation: group.op, Fields: names})
		}
		var fields []string
		if oauth {
			fields = append(fields, "authorization")
		}
		if pendingLogin && group.op == "delete" {
			fields = append(fields, "login")
		}
		if len(fields) > 0 {
			changes = append(changes, store.ConfigChange{Object: "oauth", ID: id, Operation: group.op, Fields: fields})
		}
	}
	return changes
}

func oauthChange(id, op, field string) store.ConfigChange {
	return store.ConfigChange{Object: "oauth", ID: id, Operation: op, Fields: []string{field}}
}

// ServerPatch replaces the fields that are set and keeps the rest.
type ServerPatch struct {
	Name          *string
	Description   *string
	Kind          *string
	Endpoint      *string
	Headers       *map[string]string
	Enabled       *bool
	Transport     *string
	AutoSync      *bool
	OAuth         *bool
	Command       *string
	CommandSHA256 *string
	Args          *[]string
	Env           *map[string]string
	WorkDir       *string
	RedactFields  *[]string
	RedactEmails  *bool
	// Credentials are saved with the patched definition; see saveServer.
	Credentials *map[string]string
}

func patch[T any](field *T, value *T) {
	if value != nil {
		*field = *value
	}
}

func (p ServerPatch) apply(s registry.Server) registry.Server {
	patch(&s.Name, p.Name)
	patch(&s.Description, p.Description)
	patch(&s.Kind, p.Kind)
	patch(&s.Endpoint, p.Endpoint)
	patch(&s.Headers, p.Headers)
	patch(&s.Enabled, p.Enabled)
	patch(&s.Transport, p.Transport)
	patch(&s.AutoSync, p.AutoSync)
	patch(&s.OAuth, p.OAuth)
	patch(&s.Command, p.Command)
	patch(&s.CommandSHA256, p.CommandSHA256)
	patch(&s.Args, p.Args)
	patch(&s.Env, p.Env)
	patch(&s.WorkDir, p.WorkDir)
	patch(&s.RedactFields, p.RedactFields)
	patch(&s.RedactEmails, p.RedactEmails)
	return s
}

// PatchServer updates part of a server definition under the same lock and
// validation as a full save, so a caller never has to send back fields it did
// not mean to change.
//
// Unreferenced credentials are pruned only when the patch replaces Headers or
// Env. A patch that changes the upstream target clears the saved credentials
// and OAuth session regardless; see commitServer.
func (g *Gateway) PatchServer(id string, p ServerPatch) (SavedServer, error) {
	return g.saveServer(registry.Server{ID: id}, nil, &p)
}

// SetServerCredentials updates only existing references, without returning values.
func (g *Gateway) SetServerCredentials(id string, values map[string]string) error {
	changes := map[string]string{}
	for name, value := range values {
		if !secrets.ValidEnvName(name) {
			return invalid("凭据名称必须对应此服务引用的环境变量")
		}
		changes[credentialPrefix(id)+name] = value
	}
	// Validate against the latest registry while holding the credential write lock.
	// This mutation never writes a previously read server configuration back.
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	err := g.credentials.UpdateKeysWithCommit(func([]string) (map[string]string, error) { return changes, nil }, func(keys secrets.KeyChanges) error {
		s, ok := g.registry.ReadOnly().Server(id)
		if !ok {
			return ServerNotFound()
		}
		refs := serverReferences(s)
		for name := range values {
			if !slices.Contains(refs, name) {
				return invalid("凭据名称必须对应此服务引用的环境变量")
			}
		}
		extra := credentialChanges(id, keys, false)
		if len(extra) == 0 {
			extra = []store.ConfigChange{{Object: "server_credentials", ID: id, Operation: "update"}}
		}
		return g.configAudit.Run(g.db, nil, extra, nil)
	})
	if err == nil {
		g.invalidateMCP(id)
	}
	return err
}

type CredentialStatus struct {
	Name        string `json:"name"`
	Configured  bool   `json:"configured"`
	Saved       bool   `json:"saved"`
	Environment bool   `json:"environment"`
}

func (g *Gateway) ServerCredentials(id string) ([]CredentialStatus, error) {
	if s, ok := g.registry.ReadOnly().Server(id); ok {
		return g.credentialStatuses(s), nil
	}
	return nil, ServerNotFound()
}

func (g *Gateway) credentialStatuses(s registry.Server) []CredentialStatus {
	return g.credentialStatusesFor(s, serverReferences(s))
}

func (g *Gateway) credentialStatusesFor(s registry.Server, refs []string) []CredentialStatus {
	out := make([]CredentialStatus, 0, len(refs))
	for _, name := range refs {
		saved := g.lookupServerSecretOnly(s.ID, name) != ""
		environment := serverProcessEnv(name) != ""
		out = append(out, CredentialStatus{Name: name, Configured: saved || s.Kind != "cli" && environment, Saved: saved, Environment: environment})
	}
	return out
}

type OAuthUpgradeInfo struct {
	Title    string `json:"title"`
	Endpoint string `json:"endpoint"`
	Homepage string `json:"homepage,omitempty"`
}

type ServerCredentialInfo struct {
	Persistent   bool               `json:"persistent"`
	Credentials  []CredentialStatus `json:"credentials"`
	OAuth        *OAuthStatus       `json:"oauth,omitempty"`
	OAuthUpgrade *OAuthUpgradeInfo  `json:"oauth_upgrade,omitempty"`
}

func (g *Gateway) readinessCredentials(s registry.Server, refs []string) ServerCredentialInfo {
	out := ServerCredentialInfo{Persistent: g.credentials.Persistent(), Credentials: g.credentialStatusesFor(s, refs)}
	if s.Kind == "mcp" && s.Transport != "stdio" && s.OAuth && s.Headers["Authorization"] == "" {
		out.OAuth = g.oauthStatus(s)
	}
	if upgrade := market.MatchOAuthRemote(s); upgrade != nil {
		out.OAuthUpgrade = &OAuthUpgradeInfo{Title: upgrade.Title, Endpoint: upgrade.Endpoint, Homepage: upgrade.Homepage}
	}
	return out
}

func (g *Gateway) oauthStatus(s registry.Server) *OAuthStatus {
	return &OAuthStatus{Enabled: true, Authorized: g.upstream.HasOAuthSession(s)}
}

type OAuthStatus struct {
	Enabled    bool `json:"enabled,omitempty"`
	Authorized bool `json:"authorized,omitempty"`
}

func (g *Gateway) ServerOAuthInfo(id string) (*OAuthStatus, *market.OAuthRemoteTarget, error) {
	if s, ok := g.registry.ReadOnly().Server(id); ok {
		switch s.Kind {
		case "mcp":
			var oauth *OAuthStatus
			if s.Transport != "stdio" && s.OAuth {
				oauth = g.oauthStatus(s)
			}
			return oauth, market.MatchOAuthRemote(s), nil
		case "http", "cli":
			return nil, nil, nil
		default:
			return nil, nil, invalid("未知服务协议")
		}
	}
	return nil, nil, ServerNotFound()
}

func (g *Gateway) oauthServer(id string) (registry.Server, error) {
	if s, ok := g.registry.ReadOnly().Server(id); ok {
		return registry.CloneServer(s), nil
	}
	return registry.Server{}, fault.New(fault.NotFound, "未找到指定的上游服务", nil)
}

type OAuthStartResult upstream.OAuthStartResult
type OAuthCompleteInput upstream.OAuthCompleteInput

func (g *Gateway) StartServerOAuth(ctx context.Context, id string) (OAuthStartResult, error) {
	wait, err := g.registerServerOAuth(ctx, id)
	if err != nil {
		return OAuthStartResult{}, err
	}
	result, err := wait()
	return OAuthStartResult(result), err
}

func (g *Gateway) registerServerOAuth(ctx context.Context, id string) (func() (upstream.OAuthStartResult, error), error) {
	g.publicationConfigMu.RLock()
	defer g.publicationConfigMu.RUnlock()
	s, err := g.oauthServer(id)
	if err != nil {
		return nil, err
	}
	if g.upstream == nil {
		return nil, fault.New(fault.Unavailable, "上游服务不可用", nil)
	}
	return g.upstream.RegisterOAuth(ctx, s)
}

func (g *Gateway) CompleteServerOAuth(ctx context.Context, id, sessionID string, input OAuthCompleteInput) error {
	server, err := g.oauthServer(id)
	if err != nil {
		return err
	}
	if g.upstream == nil {
		return fault.New(fault.Unavailable, "上游服务不可用", nil)
	}
	if err := g.upstream.CompleteOAuth(ctx, id, sessionID, upstream.OAuthCompleteInput(input)); err != nil {
		return err
	}
	// An exchange can persist its token before the SDK finishes the MCP
	// handshake. Logout, deletion or an endpoint edit can win during cleanup.
	g.publicationConfigMu.RLock()
	defer g.publicationConfigMu.RUnlock()
	current, err := g.oauthServer(id)
	if err != nil {
		return err
	}
	if current.Kind != server.Kind || current.Transport != server.Transport || current.Endpoint != server.Endpoint || !current.OAuth || !g.upstream.HasOAuthSession(current) {
		return fault.New(fault.NotFound, "未找到有效的 OAuth 会话", nil)
	}
	return nil
}

func (g *Gateway) ClearServerOAuth(id string) error {
	g.publicationConfigMu.Lock()
	var join func()
	defer func() {
		g.publicationConfigMu.Unlock()
		if join != nil {
			join()
		}
	}()
	servers := g.registry.Servers()
	i := slices.IndexFunc(servers, func(s registry.Server) bool { return s.ID == id })
	if i < 0 {
		return ServerNotFound()
	}
	switch servers[i].Kind {
	case "mcp":
	case "http", "cli":
		return invalid("此服务协议不支持 OAuth 会话")
	default:
		return invalid("未知服务协议")
	}
	plan := func(stored []string) (map[string]string, error) {
		changes := map[string]string{}
		for _, key := range stored {
			if strings.HasPrefix(key, "oauth/"+id+"/") {
				changes[key] = ""
			}
		}
		return changes, nil
	}
	var err error
	join, err = g.upstream.CancelOAuthAfter(id, true, func(login bool) error {
		return g.credentials.UpdateKeysWithCommit(plan, func(keys secrets.KeyChanges) error {
			var fields []string
			if len(keys.Cleared) > 0 {
				fields = append(fields, "authorization")
			}
			if login {
				fields = append(fields, "login")
			}
			return g.configAudit.Run(g.db, nil, []store.ConfigChange{{Object: "oauth", ID: id, Operation: "delete", Fields: fields}}, nil)
		})
	})
	if err != nil {
		return err
	}
	if g.Runtime != nil {
		g.Runtime.InvalidateMCP(id)
	}
	return nil
}

func (g *Gateway) DeleteServer(id string) error {
	g.publicationConfigMu.Lock()
	var join func()
	defer func() {
		g.publicationConfigMu.Unlock()
		if join != nil {
			join()
		}
	}()
	// Every writer that removes a server holds publicationConfigMu, so the
	// server cannot disappear between this check and the delete.
	if !slices.ContainsFunc(g.registry.Servers(), func(s registry.Server) bool { return s.ID == id }) {
		return ServerNotFound()
	}
	// Listed inside the credential write lock, like the pruning in saveServer.
	plan := func(stored []string) (map[string]string, error) {
		changes := map[string]string{}
		for _, key := range stored {
			if strings.HasPrefix(key, credentialPrefix(id)) || strings.HasPrefix(key, "oauth/"+id+"/") {
				changes[key] = ""
			}
		}
		return changes, nil
	}
	var err error
	join, err = g.upstream.CancelOAuthAfter(id, true, func(pendingLogin bool) error {
		return g.credentials.UpdateKeysWithCommit(plan, func(keys secrets.KeyChanges) error {
			return g.registry.DeleteServerWithCommit(id, func(r registry.Registry) error {
				return g.persistRegistry(r, credentialChanges(id, keys, pendingLogin))
			})
		})
	})
	if err == nil && g.Runtime != nil {
		g.Runtime.InvalidateMCP(id)
	}
	return err
}

func (g *Gateway) invalidateMCP(id string) {
	if g.Runtime != nil {
		g.Runtime.InvalidateMCP(id)
	}
	if g.upstream != nil {
		g.upstream.InvalidateMCP(id)
	}
}

func (g *Gateway) saveOAuthCredential(key, value string) error {
	_, rest, _ := strings.Cut(key, "/")
	id, _, _ := strings.Cut(rest, "/")
	return g.credentials.UpdateKeysWithCommit(func([]string) (map[string]string, error) { return map[string]string{key: value}, nil }, func(changed secrets.KeyChanges) error {
		if len(changed.Set)+len(changed.Cleared) == 0 {
			return nil
		}
		op := "update"
		if value == "" {
			op = "delete"
		}
		return g.configAudit.Run(g.db, nil, []store.ConfigChange{oauthChange(id, op, "authorization")}, nil)
	})
}
