package desktop

import (
	"context"
	"errors"

	"github.com/egoist/mygo/plugins/updater"

	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"

	"github.com/egoist/mygo"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
	"github.com/DengNaichen/mcp-gateway/internal/telemetry"
)

func (s *desktopService) SaveProfile(ctx context.Context, req apitypes.SaveModelProfileRequest) (apitypes.ModelProfile, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ModelProfile{}, err
	}
	return c.SaveModelProfileRequest(ctx, req)
}

func (s *desktopService) ActivateProfile(ctx context.Context, id string) (apitypes.ModelProfile, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ModelProfile{}, err
	}
	return c.ActivateModelProfile(ctx, id)
}

func (s *desktopService) DeleteProfile(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.DeleteModelProfile(ctx, id)
}

func (s *desktopService) PingProfile(ctx context.Context, req apitypes.PingModelRequest) (apitypes.PingModelResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.PingModelResult{}, err
	}
	return c.PingModel(ctx, req.Settings, req.ProfileID, req.APIKey, req.ClearKey)
}

var externalURLs = map[string]string{
	"github": "https://github.com/DengNaichen/mcp-gateway",
	"issues": "https://github.com/DengNaichen/mcp-gateway/issues",
}

func (s *desktopService) Preference(key, value string) error {
	page, err := s.localClients()
	if err != nil {
		return err
	}

	switch key {
	case "theme":
		theme := parseThemeSource(value)
		page.SetThemeSource(theme)
		mygo.Theme.SetSource(theme)
	case "lang":
		lang, ok := i18n.NormalizeLang(value)
		if !ok {
			return errors.New("unknown language")
		}
		page.SetLanguage(lang)
		mygo.RunOnMain(s.desktop.refreshLocalizedMenus)
	case "login":
		return mygo.App.SetOpenAtLogin(value == "true")
	case "alwaysShowInDock":
		show := value == "true"
		page.SetAlwaysShowInDock(show)
		s.desktop.setAlwaysShowInDock(show)
	case "communityTelemetry":
		if buildinfo.Current().Channel != "stable" || (value != "true" && value != "false") {
			return errors.New("invalid community telemetry preference")
		}
		return telemetry.SetEnabled(page.Runtime.DataDir, value == "true")
	case "openExternal":
		target, ok := externalURLs[value]
		if !ok {
			return errors.New("unknown external link")
		}
		return mygo.Shell.OpenExternal(target)
	case "update", "automaticUpdates":
		if buildinfo.Current().Channel != "stable" {
			return errors.New("updates unavailable for this build")
		}
		if key == "update" {
			updater.CheckForUpdates()
		} else {
			updater.SetAutomaticChecks(value == "true")
		}
	case "reveal":
		mygo.Shell.ShowItemInFolder(page.Runtime.DataDir)
	default:
		return errors.New("unknown preference")
	}
	return nil
}
