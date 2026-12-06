package desktop

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (s *desktopService) TestService(ctx context.Context, server apitypes.Server) (apitypes.ConnectionCheck, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ConnectionCheck{}, err
	}
	return c.TestSource(ctx, server)
}

func (s *desktopService) SaveServer(ctx context.Context, server apitypes.Server) (apitypes.SavedServer, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.SavedServer{}, err
	}
	return c.SaveServer(ctx, server)
}

func (s *desktopService) RemoveServer(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.DeleteServer(ctx, id)
}

func (s *desktopService) SyncTools(ctx context.Context, id string) (int, error) {
	c, err := s.client()
	if err != nil {
		return 0, err
	}
	return c.SyncServer(ctx, id)
}

func (s *desktopService) SetWhitelist(ctx context.Context, id string, ids []string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.EnableServerTools(ctx, id, ids)
}

func (s *desktopService) PatchTool(ctx context.Context, id string, patch apitypes.PatchToolRequest) (apitypes.Tool, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Tool{}, err
	}
	return c.PatchTool(ctx, id, patch)
}

func (s *desktopService) SetEnabled(ctx context.Context, id string, enabled bool) (apitypes.SavedServer, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.SavedServer{}, err
	}
	return c.PatchServer(ctx, id, apitypes.PatchServerRequest{Enabled: &enabled})
}

func (s *desktopService) SaveTool(ctx context.Context, tool apitypes.Tool) (apitypes.Tool, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Tool{}, err
	}
	return c.SaveTool(ctx, tool)
}

func (s *desktopService) SaveCredentials(ctx context.Context, id string, values map[string]string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.SaveServerCredentials(ctx, id, values)
}

func (s *desktopService) ClearOAuth(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.ClearServerOAuth(ctx, id)
}

func (s *desktopService) ImportAPI(ctx context.Context, server apitypes.Server, spec, url string, ops []string) (apitypes.ImportOpenAPIResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ImportOpenAPIResult{}, err
	}
	return c.ImportOpenAPI(ctx, server, []byte(spec), url, ops)
}

func (s *desktopService) Market(ctx context.Context, query string) (apitypes.MarketSearchResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.MarketSearchResult{}, err
	}
	return c.MarketServers(ctx, query)
}

func (s *desktopService) MarketIcon(ctx context.Context, id, iconURL string) (string, error) {
	c, err := s.client()
	if err != nil {
		return "", err
	}
	data, ct, err := c.MarketIcon(ctx, id, iconURL)
	if err != nil {
		var apiErr *apiclient.APIError
		if errors.As(err, &apiErr) && apiErr.Status == http.StatusNotFound {
			return "", nil
		}
		return "", err
	}
	if len(data) == 0 {
		return "", nil
	}
	ct = strings.TrimSpace(strings.Split(ct, ";")[0])
	if ct == "" {
		ct = "image/png"
	}
	return "data:" + ct + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

func (s *desktopService) InstallMarket(ctx context.Context, req apitypes.InstallMarketRequest) (apitypes.InstallMarketResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.InstallMarketResult{}, err
	}
	return c.InstallMarketServer(ctx, req)
}

func (s *desktopService) SaveSkill(ctx context.Context, req apitypes.Skill) (apitypes.Skill, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Skill{}, err
	}
	return c.SaveSkill(ctx, req)
}

func (s *desktopService) RemoveSkill(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.DeleteSkill(ctx, id)
}
