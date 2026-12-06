package request

type EventScope struct {
	Agent        string `json:"agent"`
	RepoID       string `json:"repo_id"`
	RepoName     string `json:"repo_name"`
	Kind         string `json:"kind,omitempty"`
	Root         string `json:"root"`
	GitCommonDir string `json:"git_common_dir,omitempty"`
	RemoteHint   string `json:"remote_hint,omitempty"`
	MatchedRule  string `json:"matched_rule"`
	Status       string `json:"status"`
}

// AuditMeta carries the request and decision associated with an activity row.
type AuditMeta struct {
	RepoID, ServiceID, Protocol, Action, Decision, RuleID, ApprovalID, SkillID string
}
