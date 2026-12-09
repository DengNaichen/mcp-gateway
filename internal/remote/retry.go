package remote

import (
	"context"
	"errors"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/jsonrpc"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/internal/retry"
)

// A Report belongs to a single synchronous invocation. Wire callbacks only write
// to their own attempt observation, never to this report.
type Report struct {
	Attempts          int
	Wait              time.Duration
	Outcome           string
	Failures          []AttemptFailure
	budgets           *Budgets
	scope             string
	maxAttempts       int
	authorizationUsed atomic.Bool
	dispatched        atomic.Bool
}
type AttemptFailure struct {
	Attempt        int
	Phase          string
	Reason         string
	Status         *int
	StatusProtocol string
}

// MarkDispatched records handoff of the tool request to its transport or
// managed executor. An MCP handshake or a local setup failure is not a handoff.
func MarkDispatched(ctx context.Context) {
	if r, ok := ctx.Value(reportKey{}).(*Report); ok {
		r.dispatched.Store(true)
	}
}

func (r *Report) Dispatched() bool { return r.dispatched.Load() }

func (r *Report) record(phase string, err error) {
	failure := AttemptFailure{Attempt: r.Attempts, Phase: phase, Reason: "non_retryable"}
	if e, ok := errors.AsType[*CallError](err); ok {
		failure.Reason = e.Reason
		if e.phase != "" {
			failure.Phase = e.phase
		}
		if e.RPCCode != nil {
			failure.Status, failure.StatusProtocol = e.RPCCode, "mcp"
		} else if e.Status != 0 && e.Reason != "cooldown" {
			failure.Status, failure.StatusProtocol = new(e.Status), "http"
		}
	}
	if rpc, ok := errors.AsType[*jsonrpc.Error](err); ok {
		failure.Status, failure.StatusProtocol = new(int(rpc.Code)), "mcp"
		if _, handshake := errors.AsType[*mcpHandshakeError](err); handshake {
			failure.Phase = "handshake"
		}
	}
	r.Failures = append(r.Failures, failure)
}
func (r *Report) Reasons() []string {
	reasons := make([]string, 0, len(r.Failures))
	for _, f := range r.Failures {
		reasons = append(reasons, f.Reason)
	}
	return reasons
}

type reportKey struct{}

func Observe(ctx context.Context, attempts int) (context.Context, *Report) {
	if attempts == 0 {
		attempts, _ = strconv.Atoi(os.Getenv("GATEWAY_UPSTREAM_MAX_ATTEMPTS"))
	}
	if attempts <= 0 {
		attempts = 2
	}
	r := &Report{budgets: &standaloneBudgets, maxAttempts: min(attempts, 10), Outcome: "none"}
	return context.WithValue(ctx, reportKey{}, r), r
}
func reportFor(ctx context.Context) (context.Context, *Report) {
	if r, ok := ctx.Value(reportKey{}).(*Report); ok {
		return ctx, r
	}
	return Observe(ctx, 0)
}

const minRemaining = time.Second
const maxServerDelay = 5 * time.Second
const tokenCapacity = 10

type serviceBudget struct {
	tokens int
	until  time.Time
}

// Budgets holds cooldowns and retry tokens for one owner.
type Budgets struct {
	sync.Mutex
	servers map[budgetKey]serviceBudget
}
type budgetKey struct{ scope, service string }

var standaloneBudgets Budgets

func (b *Budgets) Observe(ctx context.Context, attempts int, scope string) (context.Context, *Report) {
	ctx, r := Observe(ctx, attempts)
	r.budgets, r.scope = b, scope
	return ctx, r
}

// First attempts never spend tokens. Entries at full capacity with no cooldown
// need no storage. Service IDs are registered local configuration, never URLs.
func (r *Report) changeBudget(id string, cost int, after time.Duration) (time.Duration, bool) {
	if id == "" {
		return 0, true
	}
	budgets := r.budgets
	key := budgetKey{r.scope, id}
	budgets.Lock()
	defer budgets.Unlock()
	b, ok := budgets.servers[key]
	if !ok {
		b.tokens = tokenCapacity
	}
	granted := b.tokens >= cost
	if granted {
		b.tokens = min(tokenCapacity, b.tokens-cost)
	}
	if deadline := time.Now().Add(after); after > 0 && deadline.After(b.until) {
		b.until = deadline
	}
	left := max(time.Until(b.until), 0)
	if b.tokens == tokenCapacity && left == 0 {
		delete(budgets.servers, key)
	} else {
		if budgets.servers == nil {
			budgets.servers = make(map[budgetKey]serviceBudget)
		}
		budgets.servers[key] = b
	}
	if cost == 0 {
		return left, b.tokens >= 2
	}
	return left, granted
}

// CallError contains only safe diagnostics. Raw transport errors can contain
// query arguments, OAuth headers or an upstream response body.
type CallError struct {
	phase     string
	Reason    string
	Status    int
	RPCCode   *int
	After     time.Duration
	NotSent   bool
	Transient bool
}

func (e *CallError) Error() string {
	if e.Status != 0 {
		return "downstream returned http " + strconv.Itoa(e.Status)
	}
	return "upstream " + e.Reason
}
func publicFailure(e *CallError, write bool, timedOut bool) error {
	kind := fault.Upstream
	if timedOut {
		kind = fault.Timeout
	}
	switch {
	case write && e.NotSent:
		return fault.NewRecovery(kind, "upstream_not_dispatched", 0)
	case write:
		return fault.NewRecovery(fault.Upstream, "upstream_outcome_unknown", 0)
	case e.Status == http.StatusTooManyRequests || e.Reason == "cooldown":
		return fault.NewRecovery(fault.RateLimited, "upstream_rate_limited", e.After)
	default:
		return fault.NewRecovery(kind, "upstream_retries_exhausted", e.After)
	}
}

func waitCooldown(ctx context.Context, id string, r *Report) error {
	for {
		left, _ := r.changeBudget(id, 0, 0)
		if left == 0 {
			return ctx.Err()
		}
		deadline, limited := ctx.Deadline()
		if left > maxServerDelay || limited && time.Until(deadline)-left < minRemaining {
			return &CallError{Reason: "cooldown", Status: http.StatusTooManyRequests, After: left, NotSent: true}
		}
		start := time.Now()
		timer := time.NewTimer(left)
		select {
		case <-ctx.Done():
			timer.Stop()
			r.Wait += time.Since(start)
			return ctx.Err()
		case <-timer.C:
			r.Wait += time.Since(start)
		}
	}
}

func boundedCall(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return ctx, func() {}
	}
	return context.WithTimeout(ctx, 45*time.Second)
}

type operation struct {
	server        string
	write         bool
	handshakeOnly bool
	interactive   bool
	toolCall      bool
}

func schedule[T any](ctx context.Context, op operation, call func(context.Context) (T, error)) (T, error) {
	ctx, cancel := boundedCall(ctx)
	defer cancel()
	ctx, r := reportFor(ctx)
	policy := retry.Policy{MaxAttempts: r.maxAttempts, BaseDelay: 250 * time.Millisecond, MaxDelay: 3 * time.Second, MaxServerDelay: maxServerDelay, MinRemaining: minRemaining}
	var waitStart time.Time
	var previous error
	var throttled bool
	policy.OnRetry = func(_ int, _ time.Duration, err error) { waitStart = time.Now(); previous = err }
	verdict := func(err error) retry.Verdict {
		e, ok := errors.AsType[*CallError](err)
		if throttled {
			return retry.Verdict{}
		}
		if r.authorizationUsed.Load() || !ok || !e.Transient || op.write && !e.NotSent || e.Status == 500 && r.Attempts >= 2 {
			return retry.Verdict{}
		}
		if _, available := r.changeBudget(op.server, 0, 0); !available {
			throttled = true
			return retry.Verdict{}
		}
		return retry.Verdict{Retry: true, After: e.After}
	}
	v, err := retry.Do(ctx, policy, verdict, func(parent context.Context) (T, error) {
		var zero T
		if !waitStart.IsZero() {
			r.Wait += time.Since(waitStart)
			waitStart = time.Time{}
		}
		if err := waitCooldown(parent, op.server, r); err != nil {
			r.record("cooldown", err)
			if op.write && parent.Err() != nil {
				return zero, &CallError{Reason: "cancelled", NotSent: true}
			}
			return zero, err
		}
		if previous != nil {
			if _, ok := r.changeBudget(op.server, 2, 0); !ok {
				throttled = true
				return zero, previous
			}
		}
		r.Attempts++
		attempt := parent
		var cancel context.CancelFunc
		if !op.write && !op.interactive && r.Attempts < policy.MaxAttempts {
			attempt, cancel = context.WithTimeout(parent, 25*time.Second)
			defer cancel()
		}
		result, err := call(attempt)
		if err != nil {
			phase := "execute"
			if op.handshakeOnly {
				phase = "handshake"
			}
			r.record(phase, err)
		}
		if e, ok := errors.AsType[*CallError](err); ok && e.After > 0 {
			r.changeBudget(op.server, 0, e.After)
		}
		return result, err
	})
	if !waitStart.IsZero() {
		r.Wait += time.Since(waitStart)
	}
	if err == nil {
		if !op.handshakeOnly {
			r.changeBudget(op.server, -1, 0)
		}
		if r.Attempts > 1 {
			r.Outcome = "recovered"
		}
		return v, nil
	}
	e, ok := errors.AsType[*CallError](err)
	if !ok {
		r.Outcome = "non_retryable"
		if op.toolCall && !op.handshakeOnly {
			return v, classifyNonRetryableError(err)
		}
		return v, err
	}
	switch {
	case op.write && e.NotSent && !e.Transient:
		r.Outcome = "non_retryable"
	case op.write && !e.NotSent && (e.Transient || e.Status >= 500 || e.Reason == "unknown_delivery"):
		r.Outcome = "skipped_non_idempotent"
	case e.Reason == "cooldown" || ctx.Err() != nil || e.After > maxServerDelay:
		r.Outcome = "budget_exceeded"
	case r.authorizationUsed.Load():
		r.Outcome = "non_retryable"
	case e.Transient && r.Attempts < policy.MaxAttempts && !throttled:
		r.Outcome = "budget_exceeded"
	case e.Transient:
		r.Outcome = "exhausted"
	default:
		r.Outcome = "non_retryable"
		if op.toolCall && !op.handshakeOnly && e.phase != "handshake" {
			return v, nonRetryableCallFailure(e)
		}
		return v, err
	}
	return v, publicFailure(e, op.write, errors.Is(ctx.Err(), context.DeadlineExceeded) || e.Reason == "attempt_timeout")
}

func nonRetryableCallFailure(e *CallError) error {
	switch {
	case e.Status == http.StatusBadRequest:
		return &fault.Error{Kind: fault.Invalid, Code: "tool_rejected", Message: e.Error(), PublicMessage: e.Error()}
	case e.Status == http.StatusUnauthorized:
		return &fault.Error{Kind: fault.Unauthorized, Code: "tool_auth_failed", Message: e.Error(), PublicMessage: e.Error()}
	case e.Status == http.StatusForbidden:
		return &fault.Error{Kind: fault.Forbidden, Code: "tool_permission_denied", Message: e.Error(), PublicMessage: e.Error()}
	case e.Status == http.StatusNotFound:
		return &fault.Error{Kind: fault.NotFound, Code: "tool_rejected", Message: e.Error(), PublicMessage: e.Error()}
	case e.Status == http.StatusConflict:
		return &fault.Error{Kind: fault.Conflict, Code: "tool_rejected", Message: e.Error(), PublicMessage: e.Error()}
	case e.Status == http.StatusUnprocessableEntity:
		return &fault.Error{Kind: fault.Unprocessable, Code: "tool_rejected", Message: e.Error(), PublicMessage: e.Error()}
	case e.Status >= 400 && e.Status < 500:
		return &fault.Error{Kind: fault.Unprocessable, Code: "tool_rejected", Message: e.Error(), PublicMessage: e.Error()}
	default:
		return e
	}
}

func classifyNonRetryableError(err error) error {
	if _, handshake := errors.AsType[*mcpHandshakeError](err); handshake {
		return err
	}
	rpc, ok := errors.AsType[*jsonrpc.Error](err)
	if !ok {
		return err
	}
	msg := strings.TrimSpace(rpc.Message)
	switch rpc.Code {
	case -32602:
		if msg == "" {
			msg = "Invalid tool arguments"
		}
		return &fault.Error{Kind: fault.Invalid, Code: "tool_rejected", Message: msg, PublicMessage: msg}
	case -32601:
		if msg == "" {
			msg = "Upstream tool not found"
		}
		return &fault.Error{Kind: fault.NotFound, Code: "tool_missing", Message: msg, PublicMessage: msg}
	default:
		return err
	}
}

func Read[T any](ctx context.Context, id string, interactive bool, call func(context.Context) (T, error)) (T, error) {
	return schedule(ctx, operation{server: id, interactive: interactive}, func(ctx context.Context) (T, error) {
		v, err := call(ctx)
		if reason := networkReason(err); reason != "" {
			err = &CallError{Reason: reason, Transient: true}
		}
		return v, err
	})
}
