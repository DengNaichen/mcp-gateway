package services

import (
	"slices"
	"testing"
)

func TestBuildSkillFromDraft(t *testing.T) {
	skill, err := buildSkillFromDraft(SkillDraft{Id: " pr-review ", Name: " PR Review ", Repos: "repo-1, repo-2\nrepo-1", Services: "*"})
	if err != nil {
		t.Fatal(err)
	}
	if skill.ID != "pr-review" || skill.Name != "PR Review" || !skill.Enabled ||
		!slices.Equal(skill.AllowedRepos, []string{"repo-1", "repo-2"}) || !slices.Equal(skill.AllowedServices, []string{"*"}) {
		t.Fatalf("unexpected skill: %+v", skill)
	}
	if s, err := buildSkillFromDraft(SkillDraft{Id: "x", Repos: "", Services: ""}); err != nil || len(s.AllowedRepos) != 0 || s.AllowedRepos == nil {
		t.Fatalf("empty scope must be an explicit empty allowlist: %+v err=%v", s, err)
	}
	for _, bad := range []SkillDraft{
		{Id: "", Repos: "*", Services: "*"},
		{Id: "bad id", Repos: "*", Services: "*"},
		{Id: "ok", Repos: "*, repo-1", Services: "*"},
		{Id: "ok", Repos: "*", Services: "svc/1"},
	} {
		if _, err := buildSkillFromDraft(bad); err == nil {
			t.Fatalf("expected draft %+v to be rejected", bad)
		}
	}
}
