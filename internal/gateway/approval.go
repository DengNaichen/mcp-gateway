package gateway

import (
	"context"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/governance"
)

type Approval = governance.Approval

func (g *Gateway) Approvals(_ context.Context, status, beforeID string, limit int) ([]Approval, int, error) {
	return g.governance.Approvals(status, beforeID, limit)
}

// BootstrapApprovals captures the management list and its revision at now.
func (g *Gateway) BootstrapApprovals(now time.Time) ([]Approval, int, uint64, error) {
	return g.governance.ApprovalSnapshot(50, now)
}

// Approval returns one approval by ID.
func (g *Gateway) Approval(_ context.Context, id string) (Approval, error) {
	return g.governance.Approval(id)
}

func (g *Gateway) DecideApproval(_ context.Context, id, decision, note string) (Approval, error) {
	return g.governance.DecideApproval(id, decision, note)
}
