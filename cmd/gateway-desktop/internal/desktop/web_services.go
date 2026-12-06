package desktop

import (
	"context"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (s *overviewService) TestService(ctx context.Context, server apitypes.Server) (apitypes.ConnectionCheck, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ConnectionCheck{}, err
	}
	return c.TestSource(ctx, server)
}

func (s *overviewService) SaveServer(ctx context.Context, server apitypes.Server) (apitypes.SavedServer, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.SavedServer{}, err
	}
	return c.SaveServer(ctx, server)
}

func (s *overviewService) RemoveServer(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.DeleteServer(ctx, id)
}

func (s *overviewService) SyncTools(ctx context.Context, id string) (int, error) {
	c, err := s.client()
	if err != nil {
		return 0, err
	}
	return c.SyncServer(ctx, id)
}

func (s *overviewService) SetWhitelist(ctx context.Context, id string, ids []string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.EnableServerTools(ctx, id, ids)
}

func (s *overviewService) PatchTool(ctx context.Context, id string, patch apitypes.PatchToolRequest) (apitypes.Tool, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Tool{}, err
	}
	return c.PatchTool(ctx, id, patch)
}

func (s *overviewService) SetEnabled(ctx context.Context, id string, enabled bool) (apitypes.SavedServer, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.SavedServer{}, err
	}
	return c.PatchServer(ctx, id, apitypes.PatchServerRequest{Enabled: &enabled})
}

func (s *overviewService) SaveTool(ctx context.Context, tool apitypes.Tool) (apitypes.Tool, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Tool{}, err
	}
	return c.SaveTool(ctx, tool)
}

func (s *overviewService) SaveCredentials(ctx context.Context, id string, values map[string]string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.SaveServerCredentials(ctx, id, values)
}

func (s *overviewService) ClearOAuth(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.ClearServerOAuth(ctx, id)
}

func (s *overviewService) ImportAPI(ctx context.Context, server apitypes.Server, spec, url string, ops []string) (apitypes.ImportOpenAPIResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.ImportOpenAPIResult{}, err
	}
	return c.ImportOpenAPI(ctx, server, []byte(spec), url, ops)
}

func (s *overviewService) Market(ctx context.Context, query string) (apitypes.MarketSearchResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.MarketSearchResult{}, err
	}
	return c.MarketServers(ctx, query)
}

func (s *overviewService) InstallMarket(ctx context.Context, req apitypes.InstallMarketRequest) (apitypes.InstallMarketResult, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.InstallMarketResult{}, err
	}
	return c.InstallMarketServer(ctx, req)
}

func (s *overviewService) SaveSkill(ctx context.Context, req apitypes.Skill) (apitypes.Skill, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.Skill{}, err
	}
	return c.SaveSkill(ctx, req)
}

func (s *overviewService) RemoveSkill(ctx context.Context, id string) error {
	c, err := s.client()
	if err != nil {
		return err
	}
	return c.DeleteSkill(ctx, id)
}
