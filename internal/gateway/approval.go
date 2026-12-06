package gateway

import (
	"context"

	"github.com/DengNaichen/mcp-gateway/internal/governance"
)

type Approval = governance.Approval

func (g *Gateway) Approvals(_ context.Context, status string, limit int) ([]Approval, int, error) {
	return g.governance.Approvals(status, limit)
}

// Approval returns one approval by ID.
func (g *Gateway) Approval(_ context.Context, id string) (Approval, error) {
	return g.governance.Approval(id)
}

func (g *Gateway) DecideApproval(_ context.Context, id, decision, note string) (Approval, error) {
	return g.governance.DecideApproval(id, decision, note)
}
