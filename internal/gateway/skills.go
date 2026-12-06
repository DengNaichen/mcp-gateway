package gateway

import (
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/governance"
)

func (g *Gateway) Skills() ([]registry.Skill, error) {
	return g.governance.Skills()
}

func (g *Gateway) SaveSkill(s registry.Skill) (registry.Skill, error) {
	if err := governance.ValidateSkill(s); err != nil {
		return registry.Skill{}, err
	}
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	return g.governance.SaveSkill(s)
}

func (g *Gateway) DeleteSkill(id string) error {
	if err := governance.ValidateSkillID(id); err != nil {
		return err
	}
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	return g.governance.DeleteSkill(id)
}
