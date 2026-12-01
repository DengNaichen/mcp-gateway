package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
)

func forbidden(err error) bool {
	var e *apiclient.APIError
	return apiclient.IsUnauthorized(err) || errors.As(err, &e) && e.Status == 403
}
func readiness(s apitypes.Server, checks map[string]apitypes.ConnectionCheck) string {
	if !s.Enabled {
		return "disabled"
	}
	check, ok := checks[s.ID]
	if !ok {
		return "unchecked"
	}
	if check.Stale {
		return "stale"
	}
	if check.Status == "success" {
		return "ready"
	}
	return check.Status
}

func (c *command) status() (any, error) {
	health, err := c.client.Health(c.ctx)
	if err != nil {
		return nil, err
	}
	auth, err := c.client.AuthMe(c.ctx)
	if err != nil {
		return nil, err
	}
	out := result{"endpoint": c.endpoint, "version": health.Version, "channel": health.Channel, "instance_id": health.InstanceID, "status": health.Status, "auth": auth, "model": nil, "servers": nil, "pending_approvals": nil}
	settings, err := c.client.GetSettings(c.ctx)
	if err == nil {
		out["model"] = settings.Model
		out["credentials_persistent"] = settings.CredentialsPersistent
		if !settings.CredentialsPersistent {
			out["credentials_note"] = "Credentials are held in memory and must be set again after restart."
		}
	} else if !forbidden(err) {
		return nil, err
	}
	servers, err := c.client.ListServers(c.ctx)
	if err == nil {
		setup, e := c.client.SetupStatus(c.ctx)
		if e != nil && !forbidden(e) {
			return nil, e
		}
		counts := map[string]int{"total": len(servers), "ready": 0}
		for _, s := range servers {
			counts[readiness(s, setup.SourceChecks)]++
		}
		out["servers"] = counts
	} else if !forbidden(err) {
		return nil, err
	}
	approvals, err := c.client.Approvals(c.ctx, "pending", 500)
	if err == nil {
		out["pending_approvals"] = len(approvals)
		if len(approvals) == 500 {
			// The list endpoint caps the page at 500. Bootstrap carries the full count.
			overview, e := c.client.Bootstrap(c.ctx)
			if e != nil {
				return nil, e
			}
			out["pending_approvals"] = overview.PendingApprovals
		}
	} else if !forbidden(err) {
		return nil, err
	}
	return out, nil
}

func (c *command) registry(a *action) (any, error) {
	switch a.Name() {
	case "status", "auth status", "server list":
		if err := a.parse(""); err != nil {
			return nil, err
		}
		switch a.Name() {
		case "status":
			return c.status()
		case "auth status":
			return c.client.AuthMe(c.ctx)
		}
		servers, err := c.client.ListServers(c.ctx)
		if err != nil {
			return nil, err
		}
		setup, err := c.client.SetupStatus(c.ctx)
		if err != nil && !forbidden(err) {
			return nil, err
		}
		rows := make([]result, 0, len(servers))
		for _, s := range servers {
			rows = append(rows, result{"id": s.ID, "name": s.Name, "kind": s.Kind, "transport": s.Transport, "enabled": s.Enabled, "status": readiness(s, setup.SourceChecks)})
		}
		return rows, nil
	case "server show", "server sync", "server rm", "server enable", "server disable", "server cred list", "server oauth clear", "tool enable", "tool disable", "tool rm":
		if err := a.parse("<id>"); err != nil {
			return nil, err
		}
		id := a.Arg(0)
		switch a.Name() {
		case "server show":
			s, err := c.client.GetServer(c.ctx, id)
			if err != nil {
				return nil, err
			}
			creds, err := c.client.ServerCredentials(c.ctx, id)
			if err != nil {
				return nil, err
			}
			tools, err := c.client.ListServerTools(c.ctx, id)
			return result{"server": displayServer(s), "credentials": creds, "tool_count": len(tools)}, err
		case "server sync":
			n, err := c.client.SyncServer(c.ctx, id)
			return apitypes.SyncServerResult{Imported: n}, err
		case "server rm":
			return apitypes.Deleted{Deleted: true}, c.client.DeleteServer(c.ctx, id)
		case "server enable", "server disable":
			enabled := a.Name() == "server enable"
			s, err := c.client.PatchServer(c.ctx, id, apitypes.PatchServerRequest{Enabled: &enabled})
			return displayServer(s), err
		case "server cred list":
			return c.client.ServerCredentials(c.ctx, id)
		case "server oauth clear":
			return result{"cleared": true}, c.client.ClearServerOAuth(c.ctx, id)
		case "tool rm":
			return apitypes.Deleted{Deleted: true}, c.client.DeleteTool(c.ctx, id)
		default:
			enabled := a.Name() == "tool enable"
			return c.client.PatchTool(c.ctx, id, apitypes.PatchToolRequest{Enabled: &enabled})
		}
	case "server add", "server save":
		return c.saveServer(a)
	case "server patch":
		return c.patchServer(a)
	case "server import-openapi":
		return c.importSpec(a)
	case "server cred set", "server cred unset":
		return c.credential(a)
	case "server oauth login":
		return c.oauth(a)
	case "tool list", "tool set":
		return c.tool(a)
	default:
		return nil, errors.New("unknown action (see group --help)")
	}
}

func displayServer(s apitypes.Server) apitypes.Server {
	// These maps can contain literals from existing configurations. The
	// credentials endpoint separately supplies safe reference names.
	for _, m := range []map[string]string{s.Env, s.Headers} {
		for k := range m {
			if !refOnly.MatchString(m[k]) {
				m[k] = "[redacted]"
			}
		}
	}
	s.Endpoint = displayURL(s.Endpoint)
	if checkServerArgs(s.Args) != nil {
		s.Args = []string{"[redacted]"}
	}
	return s
}
func (c *command) saveServer(a *action) (any, error) {
	var s apitypes.Server
	file := a.String("f", "", "Server JSON file or -")
	var args *string
	if a.Name() == "server add" {
		a.StringVar(&s.ID, "id", "", "Server ID")
		a.StringVar(&s.Name, "name", "", "Server name")
		a.StringVar(&s.Kind, "kind", "mcp", "Server kind")
		a.StringVar(&s.Transport, "transport", "", "MCP transport")
		a.StringVar(&s.Endpoint, "endpoint", "", "Server URL")
		a.StringVar(&s.Command, "command", "", "Executable path")
		args = a.String("args", "", "Arguments as a JSON array or comma-separated list")
		a.BoolVar(&s.Enabled, "enabled", true, "Enable server")
	}
	if err := a.parse(""); err != nil {
		return nil, err
	}
	if *file != "" || a.Name() == "server save" {
		if a.NFlag() > 1 {
			return nil, errors.New("choose a config file or server flags")
		}
		s = apitypes.Server{}
		if err := c.jsonFile(*file, &s); err != nil {
			return nil, err
		}
	} else if args != nil && *args != "" {
		if strings.HasPrefix(strings.TrimSpace(*args), "[") {
			if err := json.Unmarshal([]byte(*args), &s.Args); err != nil {
				return nil, errors.New("invalid --args JSON array")
			}
		} else {
			s.Args = csv(*args)
		}
	}
	if a.Name() == "server add" && s.Name == "" {
		s.Name = s.ID
	}
	if err := checkPublicURL(s.Endpoint); err != nil {
		return nil, err
	}
	if err := checkRefs(s.Env); err != nil {
		return nil, err
	}
	if err := checkRefs(s.Headers); err != nil {
		return nil, err
	}
	if err := checkServerArgs(s.Args); err != nil {
		return nil, err
	}
	saved, err := c.client.SaveServer(c.ctx, s)
	return displayServer(saved), err
}
func (c *command) patchServer(a *action) (any, error) {
	file := a.String("f", "", "Patch JSON file or -")
	name := a.String("name", "", "New name")
	endpoint := a.String("endpoint", "", "New endpoint")
	enabled := a.Bool("enabled", true, "Enable server")
	if err := a.parse("<id>"); err != nil {
		return nil, err
	}
	var patch apitypes.PatchServerRequest
	if *file != "" {
		if err := c.jsonFile(*file, &patch); err != nil {
			return nil, err
		}
	}
	if a.provided("name") {
		patch.Name = name
	}
	if a.provided("endpoint") {
		patch.Endpoint = endpoint
	}
	if a.provided("enabled") {
		patch.Enabled = enabled
	}
	if a.NFlag() == 0 {
		return nil, errors.New("supply at least one patch field")
	}
	for _, refs := range []*map[string]string{patch.Env, patch.Headers} {
		if refs != nil {
			if err := checkRefs(*refs); err != nil {
				return nil, err
			}
		}
	}
	if patch.Endpoint != nil {
		if err := checkPublicURL(*patch.Endpoint); err != nil {
			return nil, err
		}
	}
	if patch.Args != nil {
		if err := checkServerArgs(*patch.Args); err != nil {
			return nil, err
		}
	}
	s, err := c.client.PatchServer(c.ctx, a.Arg(0), patch)
	return displayServer(s), err
}
func (c *command) importSpec(a *action) (any, error) {
	var s apitypes.Server
	a.StringVar(&s.ID, "server-id", "", "Server ID")
	a.StringVar(&s.Name, "name", "", "Server name")
	a.StringVar(&s.Endpoint, "base-url", "", "Base URL")
	spec := a.String("spec", "", "OpenAPI file, -, or HTTP(S) URL")
	if err := a.parse(""); err != nil {
		return nil, err
	}
	if s.ID == "" || *spec == "" {
		return nil, errors.New("--server-id and --spec are required")
	}
	if err := checkPublicURL(s.Endpoint); err != nil {
		return nil, err
	}
	existing, err := c.client.GetServer(c.ctx, s.ID)
	if err == nil {
		if existing.Kind != "" && existing.Kind != "http" {
			return nil, errors.New("OpenAPI import requires an HTTP server")
		}
		existing.Name = cmp.Or(s.Name, existing.Name)
		existing.Endpoint = cmp.Or(s.Endpoint, existing.Endpoint)
		s = existing
	} else {
		var apiErr *apiclient.APIError
		if !errors.As(err, &apiErr) || apiErr.Status != 404 {
			return nil, err
		}
		s.Name = cmp.Or(s.Name, s.ID)
		s.Kind = "http"
		s.Enabled = true
	}
	var raw []byte
	var specURL string
	if strings.HasPrefix(*spec, "http://") || strings.HasPrefix(*spec, "https://") {
		if err := checkPublicURL(*spec); err != nil {
			return nil, err
		}
		specURL = *spec
	} else {
		var err error
		raw, err = c.readFile(*spec)
		if err != nil {
			return nil, err
		}
	}
	result, err := c.client.ImportOpenAPI(c.ctx, s, raw, specURL, nil)
	if err != nil {
		return nil, err
	}
	// Older gateways return only the count. Read back a derived endpoint
	// when the request itself did not specify one.
	result.Endpoint = cmp.Or(result.Endpoint, s.Endpoint)
	if result.Endpoint == "" {
		saved, err := c.client.GetServer(c.ctx, s.ID)
		if err != nil {
			return nil, fmt.Errorf("imported %d tools, but could not read the saved endpoint: %w", result.Imported, err)
		}
		result.Endpoint = saved.Endpoint
	}
	result.Endpoint = displayURL(result.Endpoint)
	return result, nil
}
func (c *command) credential(a *action) (any, error) {
	var env string
	var stdin bool
	if a.Name() == "server cred set" {
		a.StringVar(&env, "from-env", "", "Environment variable containing the secret")
		a.BoolVar(&stdin, "stdin", false, "Read secret from stdin")
	}
	if err := a.parse("<id> <VAR>"); err != nil {
		return nil, err
	}
	if a.provided("from-env") && env == "" {
		return nil, errors.New("--from-env requires an environment variable name")
	}
	if !envName.MatchString(a.Arg(1)) {
		return nil, errors.New("invalid credential reference name")
	}
	value := ""
	if a.Name() == "server cred set" {
		var err error
		value, err = c.secret(env, stdin)
		if err != nil {
			return nil, err
		}
	}
	err := c.client.SaveServerCredentials(c.ctx, a.Arg(0), map[string]string{a.Arg(1): value})
	return apitypes.Saved{Saved: true}, privateError(err, value)
}

// A provider or proxy may include submitted input in its error message.
func privateError(err error, secrets ...string) error {
	if err == nil || errors.Is(err, errApprovalRequired) {
		return err
	}
	message := err.Error()
	for _, s := range secrets {
		if s != "" {
			message = strings.ReplaceAll(message, s, "[redacted]")
		}
	}
	if message == err.Error() {
		return err
	}
	return errors.New(message)
}
func (c *command) oauth(a *action) (any, error) {
	var req apitypes.OAuthCompleteRequest
	a.StringVar(&req.CallbackURL, "callback-url", "", "Loopback callback URL")
	a.StringVar(&req.Code, "code", "", "Authorization code (with --state)")
	a.StringVar(&req.State, "state", "", "OAuth state (with --code)")
	noSync := a.Bool("no-sync", false, "Skip tool sync after authorization")
	if err := a.parse("<id>"); err != nil {
		return nil, err
	}
	if (req.Code == "") != (req.State == "") || req.CallbackURL != "" && req.Code != "" {
		return nil, errors.New("choose --callback-url or both --code and --state")
	}
	if err := checkPublicURL(req.CallbackURL); err != nil {
		return nil, err
	}
	id := a.Arg(0)
	start, err := c.client.StartServerOAuth(c.ctx, id)
	if err != nil {
		return nil, err
	}
	if err := checkPublicURL(start.AuthorizationURL); err != nil {
		return nil, err
	}
	if err := checkPublicURL(start.RedirectURL); err != nil {
		return nil, err
	}
	if _, err := fmt.Fprintf(c.errOut, "Authorization URL: %s\nRedirect URL: %s\nExpires: %s\n", start.AuthorizationURL, start.RedirectURL, start.ExpiresAt.Format(time.RFC3339)); err != nil {
		return nil, err
	}
	if req.CallbackURL == "" && req.Code == "" {
		if _, err := fmt.Fprintln(c.errOut, "Paste the redirect URL, or press Enter to collect an SSH-forwarded loopback callback:"); err != nil {
			return nil, err
		}
		line, err := c.privateLine("")
		if err != nil && !(errors.Is(err, io.EOF) && len(line) > 0) {
			return nil, errors.New("callback input ended before a response")
		}
		req.CallbackURL = strings.TrimSpace(line)
	}
	req.SessionID = start.SessionID
	auth, err := c.client.CompleteServerOAuth(c.ctx, id, req)
	if err != nil {
		return nil, privateError(err, req.CallbackURL, req.Code, req.State)
	}
	if !auth.Authorized {
		return nil, errors.New("gateway did not confirm authorization")
	}
	if *noSync {
		return auth, nil
	}
	n, err := c.client.SyncServer(c.ctx, id)
	if err != nil {
		return nil, fmt.Errorf("authorized, but tool sync failed: %w", err)
	}
	return result{"authorized": true, "server_id": id, "imported": n}, nil
}
func (c *command) tool(a *action) (any, error) {
	if a.Name() == "tool list" {
		server := a.String("server", "", "Filter by server")
		enabled := a.Bool("enabled", true, "Filter by enabled state")
		writable := a.Bool("writable", false, "Only writable tools")
		if err := a.parse(""); err != nil {
			return nil, err
		}
		filter := apitypes.ToolFilter{ServerID: *server}
		if a.provided("enabled") {
			filter.Enabled = enabled
		}
		items, err := c.client.ListTools(c.ctx, filter)
		if err != nil {
			return nil, err
		}
		rows := make([]result, 0, len(items))
		for _, t := range items {
			if *writable && t.ReadOnly {
				continue
			}
			access := "RW"
			if t.ReadOnly {
				access = "RO"
			}
			description := []rune(strings.Join(strings.Fields(t.Description), " "))
			if len(description) > 96 {
				description = append(description[:95], '…')
			}
			rows = append(rows, result{"id": t.ID, "server": t.ServerID, "enabled": t.Enabled, "access": access, "description": string(description)})
		}
		return rows, nil
	}
	ro := a.Bool("read-only", true, "Set read-only access")
	desc := a.String("description", "", "Tool description")
	tags := a.String("tags", "", "Comma-separated tags")
	actors := a.String("actors", "", "Comma-separated actors")
	if err := a.parse("<id>"); err != nil {
		return nil, err
	}
	var patch apitypes.PatchToolRequest
	if a.NFlag() == 0 {
		return nil, errors.New("supply a tool field to change")
	}
	if a.provided("read-only") {
		patch.ReadOnly = ro
	}
	if a.provided("description") {
		patch.Description = desc
	}
	if a.provided("tags") {
		v := csv(*tags)
		patch.Tags = &v
	}
	if a.provided("actors") {
		v := csv(*actors)
		patch.Actors = &v
	}
	return c.client.PatchTool(c.ctx, a.Arg(0), patch)
}
