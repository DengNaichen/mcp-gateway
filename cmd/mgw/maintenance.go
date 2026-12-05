package main

import (
	"errors"
	"fmt"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (c *command) maintenance(a *action) (any, error) {
	switch a.Name() {
	case "maintenance status":
		if err := a.parse(""); err != nil {
			return nil, err
		}
		return c.client.Maintenance(c.ctx)
	case "maintenance artifact":
		if err := a.parse("<run_id> <name>"); err != nil {
			return nil, err
		}
		art, err := c.client.GetMaintenanceArtifact(c.ctx, a.Arg(0), a.Arg(1))
		if err != nil {
			return nil, err
		}
		if c.tableMode() {
			_, err = fmt.Fprint(c.out, art.Content)
			return nil, err
		}
		return art, nil
	case "maintenance run":
		if err := a.parse("<server_id>"); err != nil {
			return nil, err
		}
		return c.client.RunMaintenance(c.ctx, a.Arg(0), false)
	case "maintenance show", "maintenance cancel", "maintenance publish", "maintenance dismiss", "maintenance rollback":
		if err := a.parse("<run_id>"); err != nil {
			return nil, err
		}
		id := a.Arg(0)
		switch a.Name() {
		case "maintenance show":
			return c.client.GetMaintenanceRunDetails(c.ctx, id)
		case "maintenance cancel":
			return apitypes.Cancelled{Cancelled: true}, c.client.CancelMaintenanceRun(c.ctx, id)
		case "maintenance publish":
			return apitypes.Published{Published: true}, c.client.PublishMaintenanceRun(c.ctx, id, apitypes.PublishMaintenanceRequest{})
		case "maintenance dismiss":
			return apitypes.Dismissed{Dismissed: true}, c.client.DismissMaintenanceRun(c.ctx, id)
		default:
			return apitypes.RolledBack{RolledBack: true}, c.client.RollbackMaintenanceRun(c.ctx, id)
		}
	default:
		return nil, errors.New("unknown maintenance action (see maintenance --help)")
	}
}
