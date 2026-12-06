package desktop

import (
	"context"
	"errors"

	"github.com/egoist/mygo"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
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

func (s *desktopService) Preference(key, value string) error {
	page, err := s.localClients()
	if err != nil {
		return err
	}
	platform := mygoPlatform{}
	switch key {
	case "theme":
		theme := appstate.ParseThemeSource(value)
		page.SetThemeSource(theme)
		platform.SetThemeSource(theme)
	case "lang":
		lang, ok := i18n.NormalizeLang(value)
		if !ok {
			return errors.New("unknown language")
		}
		page.SetLanguage(lang)
		mygo.RunOnMain(s.desktop.refreshLocalizedMenus)
	case "login":
		return platform.SetOpenAtLogin(value == "true")
	case "update", "automaticUpdates":
		if !platform.UpdatesSupported() {
			return errors.New("updates unavailable for this build")
		}
		if key == "update" {
			platform.CheckForUpdates()
		} else {
			platform.SetAutomaticUpdateChecks(value == "true")
		}
	case "reveal":
		platform.ShowInFolder(page.Runtime.DataDir)
	default:
		return errors.New("unknown preference")
	}
	return nil
}
