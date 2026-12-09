package desktop

import (
	"context"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (s *desktopService) QueryEvents(ctx context.Context, filter apitypes.EventFilter) (apitypes.EventPage, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.EventPage{}, err
	}
	return c.QueryEvents(ctx, filter)
}

func (s *desktopService) PendingApprovals(ctx context.Context) ([]apitypes.Approval, error) {
	c, err := s.client()
	if err != nil {
		return nil, err
	}
	return c.PendingApprovals(ctx)
}
