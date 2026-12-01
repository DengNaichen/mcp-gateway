package main

import (
	"errors"

	"gatewaylab/internal/apitypes"
)

func (c *command) governance(a *action) (any, error) {
	switch a.Name() {
	case "policy list", "skill list":
		if err := a.parse(""); err != nil {
			return nil, err
		}
		if a.Name() == "policy list" {
			return c.client.Policies(c.ctx)
		}
		return c.client.Skills(c.ctx)
	case "policy rm", "skill rm":
		if err := a.parse("<id>"); err != nil {
			return nil, err
		}
		if a.Name() == "policy rm" {
			return apitypes.Deleted{Deleted: true}, c.client.DeletePolicyRule(c.ctx, a.Arg(0))
		}
		return apitypes.Deleted{Deleted: true}, c.client.DeleteSkill(c.ctx, a.Arg(0))
	case "policy eval":
		var req apitypes.PolicyEvaluateRequest
		a.StringVar(&req.ToolID, "tool", "", "Tool ID")
		a.StringVar(&req.RepoID, "repo", "", "Simulated repository")
		a.StringVar(&req.Actor, "actor", "", "Simulated actor")
		if err := a.parse(""); err != nil {
			return nil, err
		}
		if req.ToolID == "" {
			return nil, errors.New("--tool is required")
		}
		return c.client.EvaluatePolicy(c.ctx, req)
	case "policy add":
		file := a.String("f", "", "Policy JSON file or -")
		var rule apitypes.PolicyRule
		a.StringVar(&rule.Effect, "effect", "", "deny or approve")
		a.StringVar(&rule.RepoKey, "repo", "*", "Repository key")
		a.StringVar(&rule.ServiceID, "service", "*", "Service ID")
		tools := a.String("tools", "", "Comma-separated tool IDs")
		a.StringVar(&rule.Access, "access", "*", "*, ro or rw")
		a.StringVar(&rule.Actor, "actor", "", "Actor selector")
		a.StringVar(&rule.Reason, "reason", "", "Decision reason")
		if err := a.parse(""); err != nil {
			return nil, err
		}
		rule.Enabled = true
		rule.ToolIDs = csv(*tools)
		if *file != "" {
			if a.NFlag() != 1 {
				return nil, errors.New("choose -f or policy flags")
			}
			if err := c.jsonFile(*file, &rule); err != nil {
				return nil, err
			}
		}
		if rule.Effect != "deny" && rule.Effect != "approve" {
			return nil, errors.New("policy effect must be deny or approve")
		}
		return c.client.SavePolicyRule(c.ctx, rule)
	case "skill save":
		file := a.String("f", "", "Skill JSON file or -")
		var skill apitypes.Skill
		a.StringVar(&skill.ID, "id", "", "Skill ID")
		a.StringVar(&skill.Name, "name", "", "Skill name")
		a.BoolVar(&skill.Enabled, "enabled", true, "Enable skill")
		repos := a.String("repos", "", "Comma-separated allowed repositories")
		services := a.String("services", "", "Comma-separated allowed services")
		if err := a.parse(""); err != nil {
			return nil, err
		}
		skill.AllowedRepos = csv(*repos)
		skill.AllowedServices = csv(*services)
		if *file != "" {
			if a.NFlag() != 1 {
				return nil, errors.New("choose -f or skill flags")
			}
			if err := c.jsonFile(*file, &skill); err != nil {
				return nil, err
			}
		}
		if skill.ID == "" {
			return nil, errors.New("a skill ID is required")
		}
		return c.client.SaveSkill(c.ctx, skill)
	case "approval list":
		status := a.String("status", "all", "Approval status or all")
		limit := a.Int("limit", 100, "Maximum approvals")
		if err := a.parse(""); err != nil {
			return nil, err
		}
		if *limit <= 0 {
			return nil, errors.New("--limit must be positive")
		}
		if *status == "all" {
			*status = ""
		}
		return c.client.Approvals(c.ctx, *status, *limit)
	case "approval show":
		if err := a.parse("<id>"); err != nil {
			return nil, err
		}
		return c.client.GetApproval(c.ctx, a.Arg(0))
	case "approval approve", "approval deny":
		note := a.String("note", "", "Decision note")
		if err := a.parse("<id>"); err != nil {
			return nil, err
		}
		req := apitypes.ApprovalDecisionRequest{Note: *note}
		if a.Name() == "approval approve" {
			return c.client.Approve(c.ctx, a.Arg(0), req)
		}
		return c.client.Deny(c.ctx, a.Arg(0), req)
	default:
		return nil, errors.New("unknown action (see group --help)")
	}
}
