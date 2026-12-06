package governance

import (
	"errors"
	"log/slog"
	"slices"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

func (s *Service) Skills() ([]registry.Skill, error) {
	return store.Skills[registry.Skill](s.opts.Storage.DB).List()
}

func ValidateSkill(s registry.Skill) error {
	if !registry.ValidID(s.ID) || !validSkillAllowlist(s.AllowedRepos) || !validSkillAllowlist(s.AllowedServices) {
		return invalid("A skill requires a valid ID and allowlists containing IDs or a single wildcard")
	}
	return nil
}

// SaveSkill persists a validated skill under the caller's publication lock.
func (s *Service) SaveSkill(skill registry.Skill) (registry.Skill, error) {
	skill.AllowedRepos = append([]string{}, skill.AllowedRepos...)
	skill.AllowedServices = append([]string{}, skill.AllowedServices...)
	skill.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
	return skill, s.opts.ConfigAudit.Mutation(s.opts.Storage.DB, store.SkillsTable, skill.ID, "update", func(tx store.DBTX) error { return store.Skills[registry.Skill](tx).Put(skill.ID, skill) })
}

func validSkillAllowlist(ids []string) bool {
	return len(ids) == 1 && ids[0] == "*" || !slices.ContainsFunc(ids, func(id string) bool { return !registry.ValidID(id) })
}

func ValidateSkillID(id string) error {
	if !registry.ValidID(id) {
		return invalid("Invalid skill ID")
	}
	return nil
}

// DeleteSkill removes a skill after ID validation, under the same caller-held
// lock as SaveSkill.
func (s *Service) DeleteSkill(id string) error {
	return s.opts.ConfigAudit.Mutation(s.opts.Storage.DB, store.SkillsTable, id, "delete", func(tx store.DBTX) error { return store.Skills[registry.Skill](tx).Delete(id) })
}

func (s *Service) SkillAdmission(id string) policy.SkillAdmission {
	skill, err := store.Skills[registry.Skill](s.opts.Storage.DB).Get(id)
	if err != nil && !errors.Is(err, store.ErrNotFound) {
		slog.Error("read skill admission", "error", err)
	}
	return policy.SkillAdmission{Enabled: err == nil && skill.Enabled, AllowedRepos: skill.AllowedRepos, AllowedServices: skill.AllowedServices}
}
