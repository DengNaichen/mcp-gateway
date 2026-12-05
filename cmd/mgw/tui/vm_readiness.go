package tui

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

type bucket uint8

const (
	bucketAttention bucket = iota
	bucketPending
	bucketReady
	bucketDisabled
	bucketCount
)

var bucketLabels = [bucketCount]string{"Needs attention", "Pending check", "Ready", "Disabled"}

func (b bucket) String() string { return bucketLabels[b] }

// rowAction is the single in-row fix offered for a service.
type rowAction uint8

const (
	actionNone rowAction = iota
	actionCreds
	actionOAuth
	actionTest
	actionTools
)

func (a rowAction) key() string {
	return [...]string{"", "c", "o", "t", "enter"}[a]
}

type readiness struct {
	Kind        apitypes.ReadinessStatus
	Status      string // short status word for the row
	Summary     string // one-line reason
	MissingVars []string
	Refs        []string
	CredSummary string
	CheckLabel  string
	AlertTitle  string
	AlertDetail string
	Action      rowAction
}

func (r readiness) Bucket() bucket {
	switch r.Kind {
	case apitypes.ReadinessDisabled, apitypes.ReadinessDemo:
		return bucketDisabled
	case apitypes.ReadinessMissingCredentials, apitypes.ReadinessOAuthRequired, apitypes.ReadinessConnectionFailed, apitypes.ReadinessInvokeFailed:
		return bucketAttention
	case "", apitypes.ReadinessUnverified, apitypes.ReadinessNoOpenTools:
		return bucketPending
	default:
		return bucketReady
	}
}

func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func clock(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("Jan 2 15:04")
}

// presentReadiness maps a gateway assessment to terminal copy and shortcuts.
func presentReadiness(s apitypes.Server, source apitypes.ServiceReadiness, check apitypes.ConnectionCheck, hasCheck bool) readiness {
	r := readiness{Kind: source.Status, MissingVars: source.MissingVars}
	switch source.Action {
	case apitypes.ReadinessFillCredentials:
		r.Action = actionCreds
	case apitypes.ReadinessSignIn:
		r.Action = actionOAuth
	case apitypes.ReadinessTestConnection:
		r.Action = actionTest
	case apitypes.ReadinessOpenReadOnly, apitypes.ReadinessOpenTools:
		r.Action = actionTools
	}
	for _, credential := range source.Credentials.Credentials {
		r.Refs = append(r.Refs, credential.Name)
	}
	missing := r.MissingVars
	oauth := source.Credentials.OAuth
	switch {
	case len(missing) > 0:
		r.CredSummary = "Missing " + strings.Join(missing, ", ")
	case len(r.Refs) > 0:
		r.CredSummary = fmt.Sprintf("%d of %d configured", len(r.Refs), len(r.Refs))
	case oauth != nil && oauth.Authorized:
		r.CredSummary = "OAuth signed in"
	case oauth != nil:
		r.CredSummary = "OAuth not signed in"
	}
	checkAt := func(prefix string) string { return prefix + " " + clock(check.CheckedAt) }

	switch r.Kind {
	case apitypes.ReadinessDemo:
		r.Status = "Demo"
	case apitypes.ReadinessDisabled:
		r.Status = "Disabled"
		if hasCheck {
			r.CheckLabel = checkAt("Last checked") + " · historical"
		}
		if len(missing) > 0 {
			r.Summary = "Missing " + strings.Join(missing, ", ")
		}
	case apitypes.ReadinessMissingCredentials:
		joined := strings.Join(missing, ", ")
		r.Status = "Missing credential"
		r.Summary = "Missing " + joined
		r.AlertTitle = "Missing credential: " + joined
		r.AlertDetail = "Agent calls to this service fail until the gateway holds " + joined + "."
		if s.Kind == "cli" {
			r.AlertDetail = "The CLI runs inside the gateway process, which needs " + joined + "; a variable in your shell does not reach it."
		}
		if fail := source.InvokeFailure; fail != nil {
			r.Summary = fmt.Sprintf("Missing %s · %s failed", joined, fail.ToolID)
		}
		if upgrade := source.Credentials.OAuthUpgrade; upgrade != nil {
			r.AlertDetail += " Or switch to " + upgrade.Title + " (" + safeEndpoint(upgrade.Endpoint) + ") with OAuth."
		}
		r.CheckLabel = "Not checked"
		if hasCheck {
			r.CheckLabel = checkAt(map[bool]string{true: "Failed", false: "Passed"}[check.Status == "error"])
		}
	case apitypes.ReadinessOAuthRequired:
		r.Status = "OAuth sign-in required"
		r.Summary = "OAuth sign-in required"
		r.AlertTitle = "OAuth sign-in required"
		r.AlertDetail = "Sign in to " + s.Name + " with the headless OAuth flow (o)."
		r.CheckLabel = "Unauthorized"
		if hasCheck && check.Status == "error" && !check.Stale {
			r.Status, r.AlertTitle = "OAuth failed", "OAuth sign-in failed"
			r.CheckLabel = checkAt("Failed")
			if d := strings.TrimSpace(check.Detail); d != "" {
				r.AlertDetail = d
			}
		}
	case apitypes.ReadinessConnectionFailed:
		r.Status = "Connection failed"
		r.Summary = cmp(strings.TrimSpace(check.Detail), strings.TrimSpace(check.Message))
		r.AlertTitle = cmp(strings.TrimSpace(check.Message), "Connection check failed")
		r.AlertDetail = strings.TrimSpace(check.Detail)
		r.CheckLabel = checkAt("Failed")
	case apitypes.ReadinessInvokeFailed:
		r.Status = "Calls failing"
		if fail := source.InvokeFailure; fail != nil {
			r.AlertDetail = cmp(fail.Detail, "upstream call failed")
			r.Summary = fail.ToolID + ": " + r.AlertDetail
			r.AlertTitle = fmt.Sprintf("%s failed at %s", fail.ToolID, clock(fail.Time))
		}
		r.CheckLabel = "Not checked"
		if hasCheck && check.Status == "error" {
			r.CheckLabel = checkAt("Failed")
		} else if hasCheck {
			r.CheckLabel = checkAt("Passed")
		}
	case "", apitypes.ReadinessUnverified:
		r.Status = "Pending check"
		r.Summary, r.CheckLabel = "Not checked", "Not checked"
		r.AlertTitle, r.AlertDetail = "Not verified", "Run a connection check (t) to verify this service."
		if hasCheck && check.Stale {
			r.Summary = "Definition changed since " + clock(check.CheckedAt)
			r.CheckLabel = checkAt("Stale since")
			r.AlertTitle = "Check is stale"
		}
	case apitypes.ReadinessNoOpenTools:
		r.Status = "No open tools"
		r.CheckLabel = checkAt("Passed")
		if source.ToolCount == 0 {
			r.Summary = "No tools imported"
			r.AlertTitle, r.AlertDetail = "No tools imported", "The connection works but the service exposes no tools yet."
		} else {
			r.Summary = fmt.Sprintf("0 of %d tools open", source.ToolCount)
			r.AlertTitle, r.AlertDetail = "No tool is open", "Enable tools in the list below (space) so agents can use this service."
		}
	case apitypes.ReadinessReady:
		r.Status = "Ready"
		r.CheckLabel = checkAt("Passed")
		r.Summary = fmt.Sprintf("%d/%d tools", source.EnabledTools, source.ToolCount)
	}
	return r
}

// serviceRow is one service with its evaluated readiness.
type serviceRow struct {
	Server apitypes.Server
	Tools  []apitypes.Tool
	Ready  readiness
}

// triage groups non-demo services: buckets in urgency order,
// names (then IDs) within a bucket.
func triage(servers []apitypes.Server, tools []apitypes.Tool, setup apitypes.SetupStatus) [bucketCount][]serviceRow {
	byServer := map[string][]apitypes.Tool{}
	for _, t := range tools {
		byServer[t.ServerID] = append(byServer[t.ServerID], t)
	}
	var out [bucketCount][]serviceRow
	for _, s := range servers {
		if s.Demo {
			continue
		}
		check, hasCheck := setup.SourceChecks[s.ID]
		r := presentReadiness(s, setup.SourceReadiness[s.ID], check, hasCheck)
		b := r.Bucket()
		out[b] = append(out[b], serviceRow{Server: s, Tools: byServer[s.ID], Ready: r})
	}
	for b := range out {
		slices.SortFunc(out[b], func(x, y serviceRow) int {
			if c := strings.Compare(strings.ToLower(x.Server.Name), strings.ToLower(y.Server.Name)); c != 0 {
				return c
			}
			return strings.Compare(x.Server.ID, y.Server.ID)
		})
	}
	return out
}
