package governance

import (
	"slices"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

func (s *Service) Skills() ([]registry.Skill, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]registry.Skill, len(s.skills))
	for i, skill := range s.skills {
		out[i] = cloneSkill(skill)
	}
	return out, nil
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
	if err := s.opts.ConfigAudit.Mutation(s.opts.Storage.DB, store.SkillsTable, skill.ID, "update", func(tx store.DBTX) error {
		return store.Skills[registry.Skill](tx).Put(skill.ID, skill)
	}); err != nil {
		return skill, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	saved := cloneSkill(skill)
	s.skillByID[skill.ID] = saved
	if i := slices.IndexFunc(s.skills, func(old registry.Skill) bool { return old.ID == skill.ID }); i >= 0 {
		s.skills[i] = saved
	} else {
		s.skills = append(s.skills, saved)
	}
	return skill, nil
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
	if err := s.opts.ConfigAudit.Mutation(s.opts.Storage.DB, store.SkillsTable, id, "delete", func(tx store.DBTX) error {
		return store.Skills[registry.Skill](tx).Delete(id)
	}); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.skillByID, id)
	s.skills = slices.DeleteFunc(s.skills, func(skill registry.Skill) bool { return skill.ID == id })
	return nil
}

func (s *Service) SkillAdmission(id string) policy.SkillAdmission {
	s.mu.RLock()
	defer s.mu.RUnlock()
	skill := cloneSkill(s.skillByID[id])
	return policy.SkillAdmission{Enabled: skill.Enabled, AllowedRepos: skill.AllowedRepos, AllowedServices: skill.AllowedServices}
}

func cloneSkill(skill registry.Skill) registry.Skill {
	skill.AllowedRepos = slices.Clone(skill.AllowedRepos)
	skill.AllowedServices = slices.Clone(skill.AllowedServices)
	return skill
}
