package main

import (
	"cmp"
	"errors"

	"github.com/DengNaichen/mcp-gateway/cmd/mgw/internal/redact"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (c *command) model(a *action) (any, error) {
	switch a.Name() {
	case "model list", "model status":
		if err := a.parse(""); err != nil {
			return nil, err
		}
		profiles, err := c.client.ListModelProfiles(c.ctx)
		if err != nil {
			return nil, err
		}
		if a.Name() == "model list" {
			for i := range profiles.Items {
				profiles.Items[i].BaseURL = redact.URL(profiles.Items[i].BaseURL)
			}
			if c.tableMode() {
				rows := make([]result, 0, len(profiles.Items))
				for _, p := range profiles.Items {
					mark := ""
					if p.Active || p.ID == profiles.ActiveID {
						mark = "*"
					}
					rows = append(rows, result{"active": mark, "id": p.ID, "base_url": p.BaseURL, "model": p.Model, "key_configured": p.KeyConfigured})
				}
				return rows, nil
			}
			return profiles, nil
		}
		settings, err := c.client.GetSettings(c.ctx)
		settings.BaseURL = redact.URL(settings.BaseURL)
		return struct {
			apitypes.SettingsStatus
			ActiveID string `json:"active_id"`
		}{settings, profiles.ActiveID}, err
	case "model use", "model rm":
		if err := a.parse("<id>"); err != nil {
			return nil, err
		}
		if a.Name() == "model use" {
			p, err := c.client.ActivateModelProfile(c.ctx, a.Arg(0))
			p.BaseURL = redact.URL(p.BaseURL)
			return p, err
		}
		return apitypes.Deleted{Deleted: true}, c.client.DeleteModelProfile(c.ctx, a.Arg(0))
	case "model add", "model set", "model ping":
		return c.configureModel(a)
	default:
		return nil, errors.New("unknown model action (see model --help)")
	}
}
func (c *command) profile(id string) (apitypes.ModelProfile, error) {
	list, err := c.client.ListModelProfiles(c.ctx)
	if err != nil {
		return apitypes.ModelProfile{}, err
	}
	for _, p := range list.Items {
		if p.ID == id {
			return p, nil
		}
	}
	return apitypes.ModelProfile{}, errors.New("model profile not found")
}
func (c *command) configureModel(a *action) (any, error) {
	ping := a.Name() == "model ping"
	base := a.String("base-url", "", "Model API base URL")
	model := a.String("model", "", "Model identifier")
	env := a.String("api-key-env", "", "Environment variable containing the API key")
	var id, name string
	var maxTools, timeout int
	var stdin, skip, keep bool
	if ping {
		a.StringVar(&id, "profile", "", "Saved profile ID")
	} else {
		a.StringVar(&id, "id", "", "Profile ID")
		a.StringVar(&name, "name", "", "Profile ID (same as --id)")
		a.IntVar(&maxTools, "max-tools", 4, "Maximum tools to return")
		a.IntVar(&timeout, "timeout", 45, "Request timeout in seconds")
		a.BoolVar(&stdin, "api-key-stdin", false, "Read the API key from stdin")
		a.BoolVar(&skip, "skip-ping", false, "Save without a connectivity check")
		a.BoolVar(&keep, "keep-active", false, "Keep current active profile")
	}
	if err := a.parse(""); err != nil {
		return nil, err
	}
	if id != "" && name != "" && name != id {
		return nil, errors.New("profiles have one identifier: use either --name or --id")
	}
	if err := redact.CheckURL(*base); err != nil {
		return nil, err
	}
	id = cmp.Or(id, name)
	s := apitypes.Settings{BaseURL: *base, Model: *model, MaxTools: maxTools, TimeoutSeconds: timeout}
	switch {
	case a.Name() == "model set" || ping && id != "":
		if id == "" {
			return nil, errors.New("model set requires --id")
		}
		p, err := c.profile(id)
		if err != nil {
			return nil, err
		}
		s.BaseURL = cmp.Or(*base, p.BaseURL)
		s.Model = cmp.Or(*model, p.Model)
		if !a.provided("max-tools") {
			s.MaxTools = p.MaxTools
		}
		if !a.provided("timeout") {
			s.TimeoutSeconds = p.TimeoutSeconds
		}
	case ping && (*base == "" || *model == ""):
		settings, err := c.client.GetSettings(c.ctx)
		if err != nil {
			return nil, err
		}
		s = settings.Settings
		s.BaseURL = cmp.Or(*base, s.BaseURL)
		s.Model = cmp.Or(*model, s.Model)
	}
	if err := redact.CheckURL(s.BaseURL); err != nil {
		return nil, err
	}
	var key string
	if a.provided("api-key-env") || stdin {
		if a.provided("api-key-env") && *env == "" {
			return nil, errors.New("expected an environment variable name")
		}
		var err error
		key, err = c.secret(*env, stdin)
		if err != nil {
			return nil, err
		}
	}
	if ping {
		p, err := c.client.PingModel(c.ctx, s, id, key, false)
		return p, privateError(err, key)
	}
	req := apitypes.SaveModelProfileRequest{ModelProfile: apitypes.ModelProfile{ID: id, Model: s.Model, BaseURL: s.BaseURL, MaxTools: s.MaxTools, TimeoutSeconds: s.TimeoutSeconds}, KeyUpdate: apitypes.KeyUpdate{APIKey: key}, SkipPing: skip, KeepActive: keep}
	p, err := c.client.SaveModelProfileRequest(c.ctx, req)
	p.BaseURL = redact.URL(p.BaseURL)
	return p, privateError(err, key)
}
