package approval

import (
	"context"
	"time"
)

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

// Backend persists approval state across requests. Lookup must account for expiry. Claim must atomically verify id, binding,
// approved status and expiry, then return a unique, nonempty execution lease.
// The runtime calls Consume even after execution fails, with request values
// preserved and cancellation detached. Bound storage I/O in the backend. A
// finalization error can reach the caller after the upstream action succeeded.
type Backend interface {
	Request(context.Context, Request) (Prompt, error)
	Lookup(ctx context.Context, id string) (Record, error)
	Claim(ctx context.Context, id, binding string) (string, error)
	Revoke(ctx context.Context, id, binding string) error
	Consume(ctx context.Context, id, lease string) error
}

// TimedBackend bounds execution by its lease lifetime, measured conservatively
// from immediately before Claim. Backends without expiring leases need only Backend.
type TimedBackend interface {
	Backend
	ExecutionLeaseDuration() time.Duration
}
