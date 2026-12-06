package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/DengNaichen/mcp-gateway/cmd/mgw/internal/redact"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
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
	return cmp.Or(check.Status, "unchecked")
}

func (c *command) status() (any, error) {
	health, err := c.client.Health(c.ctx)
	if err != nil {
		return nil, err
	}
	out := result{"endpoint": c.endpoint, "version": health.Version, "channel": health.Channel, "instance_id": health.InstanceID, "status": health.Status, "model": nil, "servers": nil, "pending_approvals": nil}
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
	case "status", "server list":
		if err := a.parse(""); err != nil {
			return nil, err
		}
		if a.Name() == "status" {
			return c.status()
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
			return displayServer(s.Server), err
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
	case "server oauth start", "server oauth complete", "server oauth login":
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
				m[k] = redact.Placeholder
			}
		}
	}
	s.Endpoint = redact.URL(s.Endpoint)
	if s.Args != nil {
		s.Args = redact.Args(s.Args)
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
	if err := redact.CheckURL(s.Endpoint); err != nil {
		return nil, err
	}
	if err := checkRefs(s.Env); err != nil {
		return nil, err
	}
	if err := checkRefs(s.Headers); err != nil {
		return nil, err
	}
	if err := redact.CheckArgs(s.Args); err != nil {
		return nil, err
	}
	if current, err := c.client.GetServer(c.ctx, s.ID); err == nil {
		c.warnTargetChange(current, s, false)
	}
	saved, err := c.client.SaveServer(c.ctx, s)
	if err != nil {
		return nil, err
	}
	c.reportCleared(s.ID, saved.ClearedCredentials, saved.OAuthCleared)
	return displayServer(saved.Server), nil
}

// warnTargetChange tells the user, before the write, that saving next over
// current clears the server's saved credentials. It goes to stderr so the
// command's output stays machine-readable.
func (c *command) warnTargetChange(current, next apitypes.Server, credentialsSupplied bool) {
	if !apiclient.UpstreamTargetChanged(current, next) {
		return
	}
	if credentialsSupplied {
		_, _ = fmt.Fprintf(c.errOut, "warning: this changes the upstream target of %s; the gateway clears its saved credentials not supplied in \"credentials\" and its OAuth session.\n", current.ID)
		return
	}
	_, _ = fmt.Fprintf(c.errOut, "warning: this changes the upstream target of %s; the gateway clears its saved credentials and OAuth session. Re-enter them with `%s server cred set`.\n", current.ID, commandName())
}

// reportCleared lists, on stderr, the credential names a save cleared.
func (c *command) reportCleared(id string, names []string, oauth bool) {
	if len(names) > 0 {
		_, _ = fmt.Fprintf(c.errOut, "cleared saved credentials of %s: %s\n", id, strings.Join(names, ", "))
	}
	if oauth {
		_, _ = fmt.Fprintf(c.errOut, "cleared OAuth session of %s; authorize again with `%s server oauth login`\n", id, commandName())
	}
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
		if err := redact.CheckURL(*patch.Endpoint); err != nil {
			return nil, err
		}
	}
	if patch.Args != nil {
		if err := redact.CheckArgs(*patch.Args); err != nil {
			return nil, err
		}
	}
	setsTarget := patch.Kind != nil || patch.Endpoint != nil || patch.Transport != nil || patch.Command != nil || patch.CommandSHA256 != nil || patch.Args != nil || patch.WorkDir != nil
	if setsTarget {
		if current, err := c.client.GetServer(c.ctx, a.Arg(0)); err == nil {
			c.warnTargetChange(current, applyServerPatch(current, patch), patch.Credentials != nil)
		}
	}
	s, err := c.client.PatchServer(c.ctx, a.Arg(0), patch)
	if err != nil {
		return nil, err
	}
	c.reportCleared(a.Arg(0), s.ClearedCredentials, s.OAuthCleared)
	return displayServer(s.Server), nil
}

// applyServerPatch previews the target fields a patch sets.
func applyServerPatch(s apitypes.Server, p apitypes.PatchServerRequest) apitypes.Server {
	for _, f := range []struct {
		dst *string
		src *string
	}{{&s.Kind, p.Kind}, {&s.Endpoint, p.Endpoint}, {&s.Transport, p.Transport}, {&s.Command, p.Command}, {&s.CommandSHA256, p.CommandSHA256}, {&s.WorkDir, p.WorkDir}} {
		if f.src != nil {
			*f.dst = *f.src
		}
	}
	if p.Args != nil {
		s.Args = *p.Args
	}
	return s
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
	if err := redact.CheckURL(s.Endpoint); err != nil {
		return nil, err
	}
	existing, err := c.client.GetServer(c.ctx, s.ID)
	if err == nil {
		if existing.Kind != "" && existing.Kind != "http" {
			return nil, errors.New("OpenAPI import requires an HTTP server")
		}
		next := existing
		next.Name = cmp.Or(s.Name, existing.Name)
		next.Endpoint = cmp.Or(s.Endpoint, existing.Endpoint)
		c.warnTargetChange(existing, next, false)
		s = next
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
		if err := redact.CheckURL(*spec); err != nil {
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
	c.reportCleared(s.ID, result.ClearedCredentials, result.OAuthCleared)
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
	result.Endpoint = redact.URL(result.Endpoint)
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
	return c.client.PatchTool(c.ctx, a.Arg(0), patch)
}
