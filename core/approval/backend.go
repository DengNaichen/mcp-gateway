package approval

import "context"

type Challenge struct {
	ApprovalID string `json:"approval_id"`
	ExpiresIn  int    `json:"expires_in"`
	Message    string `json:"message"`
	Summary    string `json:"summary"`
}

type Prompt struct {
	Status    string
	Challenge Challenge
}

// Request contains only redacted arguments for operator review. Binding is the
// digest of the original request, principal and upstream target.
type Request struct {
	Subject, Agent, RequesterSession string
	RepoID, RepoName                 string
	Protocol, ServiceID, Action      string
	RuleID, Reason, Binding          string
	ReadOnly                         bool
	Arguments                        any
}

type Record struct {
	Binding, Status, RuleID string
	Challenge               Challenge
}

// Lookup must account for expiry. Claim must atomically verify id, binding,
// approved status and expiry, then return a unique, nonempty execution lease.
// Consume finalizes that lease even if upstream execution failed.
type Backend interface {
	Request(context.Context, Request) (Prompt, error)
	Lookup(ctx context.Context, id string) (Record, error)
	Claim(ctx context.Context, id, binding string) (string, error)
	Revoke(ctx context.Context, id, binding string) error
	Consume(ctx context.Context, id, lease string) error
}
