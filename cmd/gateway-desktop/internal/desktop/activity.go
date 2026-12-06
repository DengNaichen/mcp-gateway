package desktop

import (
	"context"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (s *overviewService) QueryEvents(ctx context.Context, filter apitypes.EventFilter) (apitypes.EventPage, error) {
	c, err := s.client()
	if err != nil {
		return apitypes.EventPage{}, err
	}
	return c.QueryEvents(ctx, filter)
}
