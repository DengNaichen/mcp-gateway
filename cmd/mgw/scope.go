package main

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

func (c *command) scope(a *action) (any, error) {
	switch a.Name() {
	case "scope show":
		if err := a.parse(""); err != nil {
			return nil, err
		}
		scopes, err := c.client.GetScopes(c.ctx)
		if err != nil {
			return nil, err
		}
		effective := map[string][]apitypes.ServiceGrant{}
		for _, repo := range scopes.Repositories {
			effective[repo.ID], _ = grantsFor(scopes.Rules, repo.ID)
		}
		return struct {
			apitypes.ScopeOverview
			Effective map[string][]apitypes.ServiceGrant `json:"effective"`
		}{scopes, effective}, nil
	case "scope enforce":
		if err := a.parse("<on|off>"); err != nil {
			return nil, err
		}
		mode := a.Arg(0)
		if mode != "on" && mode != "off" {
			return nil, errors.New("scope enforce takes on or off")
		}
		return apitypes.ScopeModeRequest{Enforce: mode == "on"}, c.client.SetScopeMode(c.ctx, mode == "on")
	case "scope repo add":
		name := a.String("name", "", "Repository name")
		if err := a.parse("<path>"); err != nil {
			return nil, err
		}
		info, err := workspace.Identify(c.ctx, a.Arg(0))
		if err != nil {
			return nil, err
		}
		req := apitypes.SaveRepositoryRequest{Name: cmp.Or(*name, info.Name), RemoteHint: info.RemoteHint}
		if info.CommonDir != "" {
			req.GitCommonDirs = []string{info.CommonDir}
		} else {
			req.RootPaths = []string{info.Root}
		}
		return c.client.SaveRepository(c.ctx, req)
	case "scope repo rm", "scope rule rm":
		if err := a.parse("<repo_key>"); err != nil {
			return nil, err
		}
		if a.Name() == "scope repo rm" {
			return apitypes.Deleted{Deleted: true}, c.client.DeleteRepository(c.ctx, a.Arg(0))
		}
		return apitypes.Deleted{Deleted: true}, c.client.DeleteScopeRule(c.ctx, a.Arg(0))
	case "scope snippet":
		if err := a.parse("<agent>"); err != nil {
			return nil, err
		}
		snippet, err := c.client.GetHookSnippet(c.ctx, a.Arg(0))
		if err != nil {
			return nil, err
		}
		if c.tableMode() {
			_, err = fmt.Fprintln(c.out, snippet.Snippet)
			return nil, err
		}
		return snippet, nil
	case "scope grant", "scope revoke":
		return c.editGrants(a)
	default:
		return nil, errors.New("unknown scope action (see scope --help)")
	}
}

// An explicit rule, including one with no grants, shadows the default.
func grantsFor(rules []apitypes.ScopeRule, key string) ([]apitypes.ServiceGrant, bool) {
	fallback := []apitypes.ServiceGrant{}
	for _, rule := range rules {
		if rule.RepoKey == key {
			return slices.Clone(rule.Grants), true
		}
		if rule.RepoKey == "*" {
			fallback = rule.Grants
		}
	}
	return slices.Clone(fallback), false
}
func (c *command) editGrants(a *action) (any, error) {
	var access, tools string
	grant := a.Name() == "scope grant"
	if grant {
		a.StringVar(&access, "access", "ro", "Access for the service: ro or rw")
		a.StringVar(&tools, "tools", "", "Comma-separated tool subset (empty for all)")
	}
	if err := a.parse("<repo_key> <server_id>"); err != nil {
		return nil, err
	}
	if grant && access != "ro" && access != "rw" {
		return nil, errors.New("--access must be ro or rw")
	}
	scopes, err := c.client.GetScopes(c.ctx)
	if err != nil {
		return nil, err
	}
	key, id := a.Arg(0), a.Arg(1)
	items, explicit := grantsFor(scopes.Rules, key)
	idx := slices.IndexFunc(items, func(g apitypes.ServiceGrant) bool { return g.ServerID == id })
	switch {
	case !grant:
		if idx < 0 {
			return result{"changed": false}, nil
		}
		items = slices.Delete(items, idx, idx+1)
	case idx < 0:
		items = append(items, apitypes.ServiceGrant{ServerID: id, Access: access, ToolIDs: csv(tools)})
	default:
		if a.provided("access") {
			items[idx].Access = access
		}
		if a.provided("tools") {
			items[idx].ToolIDs = csv(tools)
		}
	}
	saved, err := c.client.SaveScopeRule(c.ctx, apitypes.ScopeRule{RepoKey: key, Grants: items})
	if err == nil && key != "*" {
		switch {
		case len(items) == 0:
			_, err = fmt.Fprintf(c.errOut, "Repository %q now has an explicit empty rule granting no access. Use %s scope rule rm %q to restore inheritance.\n", key, commandName(), key)
		case !explicit:
			_, err = fmt.Fprintf(c.errOut, "Repository %q now has an explicit rule and no longer inherits changes to *. Use %s scope rule rm %q to restore inheritance.\n", key, commandName(), key)
		}
	}
	return saved, err
}
