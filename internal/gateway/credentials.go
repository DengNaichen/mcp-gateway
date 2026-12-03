package gateway

import (
	"context"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"gatewaylab/internal/activity"
	"gatewaylab/internal/cliexec"
	"gatewaylab/internal/fault"
	"gatewaylab/internal/market"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/secrets"
	"gatewaylab/internal/upstream"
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
	saved, cancel, err := g.commitServer(previous, s, values, prune, func() error { return g.registry.SaveServer(s, tools...) })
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
// When the upstream target changes (targetFingerprint), every saved
// credential of the server that this save does not supply again is cleared,
// together with its OAuth session: a secret entered for one target is never
// sent to another. The server then reports those credentials as missing.
func (g *Gateway) commitServer(previous, next registry.Server, values map[string]string, prune bool, commit func() error) (SavedServer, func(), error) {
	retarget := previous.ID != "" && targetFingerprint(previous) != targetFingerprint(next)
	var join func()
	if previous.ID != "" && (retarget || previous.OAuth != next.OAuth) {
		// Revoke an in-flight authorization's writer before clearing, so it
		// cannot store a token for the old target afterwards.
		join = g.upstream.CancelOAuth(next.ID)
	}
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
	if err := g.credentials.UpdateKeys(plan, commit); err != nil {
		return SavedServer{}, join, err
	}
	if retarget && g.upstream != nil {
		g.upstream.ForgetOAuth(next.ID)
	}
	if (len(out.ClearedCredentials) > 0 || out.OAuthCleared) && g.activity != nil {
		g.activity.RecordAudit("config", "credentials_cleared", next.ID, time.Now(), activity.AuditMeta{ServiceID: next.ID}, struct {
			Reason             string   `json:"reason"`
			ClearedCredentials []string `json:"cleared_credentials,omitempty"`
			OAuthCleared       bool     `json:"oauth_cleared,omitempty"`
		}{"upstream_target_changed", out.ClearedCredentials, out.OAuthCleared})
	}
	return out, join, nil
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
	return g.credentials.Update(changes, func() error {
		for _, s := range g.registry.Snapshot().Servers {
			if s.ID != id {
				continue
			}
			refs := serverReferences(s)
			for name := range values {
				if !slices.Contains(refs, name) {
					return invalid("凭据名称必须对应此服务引用的环境变量")
				}
			}
			return nil
		}
		return ServerNotFound()
	})
}

type CredentialStatus struct {
	Name        string `json:"name"`
	Configured  bool   `json:"configured"`
	Saved       bool   `json:"saved"`
	Environment bool   `json:"environment"`
}

func (g *Gateway) ServerCredentials(id string) ([]CredentialStatus, error) {
	for _, s := range g.registry.Snapshot().Servers {
		if s.ID != id {
			continue
		}
		out := []CredentialStatus{}
		for _, name := range serverReferences(s) {
			saved := g.lookupServerSecretOnly(id, name) != ""
			environment := serverProcessEnv(name) != ""
			out = append(out, CredentialStatus{Name: name, Configured: saved || s.Kind != "cli" && environment, Saved: saved, Environment: environment})
		}
		return out, nil
	}
	return nil, ServerNotFound()
}

type OAuthStatus struct {
	Enabled    bool `json:"enabled,omitempty"`
	Authorized bool `json:"authorized,omitempty"`
}

func (g *Gateway) ServerOAuthInfo(id string) (*OAuthStatus, *market.OAuthRemoteTarget, error) {
	for _, s := range g.registry.Snapshot().Servers {
		if s.ID != id {
			continue
		}
		switch s.Kind {
		case "mcp":
			var oauth *OAuthStatus
			if s.Transport != "stdio" && s.OAuth {
				oauth = &OAuthStatus{
					Enabled: true, Authorized: g.upstream != nil && g.upstream.HasOAuthSession(s),
				}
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
	for _, s := range g.registry.Servers() {
		if s.ID == id {
			return s, nil
		}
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
	join = g.upstream.CancelOAuth(id)
	changes := map[string]string{}
	for _, key := range g.credentials.Prefix("oauth/" + id + "/") {
		changes[key] = ""
	}
	if len(changes) > 0 {
		if err := g.credentials.Update(changes, nil); err != nil {
			return err
		}
	}
	if g.upstream != nil {
		g.upstream.ForgetOAuth(id)
	}
	return nil
}

func (g *Gateway) DeleteServer(id string) error {
	g.publicationConfigMu.Lock()
	join := g.upstream.CancelOAuth(id)
	defer join()
	defer g.publicationConfigMu.Unlock()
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
	err := g.credentials.UpdateKeys(plan, func() error { return g.registry.DeleteServer(id) })
	if err == nil && g.upstream != nil {
		g.upstream.ForgetOAuth(id)
	}
	return err
}
