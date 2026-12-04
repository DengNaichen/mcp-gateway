package tui

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"gatewaylab/internal/apitypes"
)

// Readiness mirrors cmd/gateway-desktop/internal/app/service_readiness.go: a service
// is evaluated into one state, and states fold into four triage buckets
// ordered by urgency. A caller's own mistake (bad arguments, missing scope)
// never marks an upstream service down.

type readinessKind uint8

const (
	readyOK readinessKind = iota
	readyDisabled
	readyDemo
	readyMissingCreds
	readyOAuthRequired
	readyConnError
	readyInvokeError
	readyUnverified
	readyNoOpenTools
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
	Kind        readinessKind
	Status      string // short status word for the row
	Summary     string // one-line reason
	MissingVars []string
	Refs        []string
	CredSummary string
	CheckLabel  string
	AlertTitle  string
	AlertDetail string
	Action      rowAction
	Checking    bool // credentials not loaded yet; counts are provisional
}

func (r readiness) Bucket() bucket {
	switch r.Kind {
	case readyDisabled, readyDemo:
		return bucketDisabled
	case readyMissingCreds, readyOAuthRequired, readyConnError, readyInvokeError:
		return bucketAttention
	case readyUnverified, readyNoOpenTools:
		return bucketPending
	default:
		return bucketReady
	}
}

// referencedEnvVars lists the sorted ${VAR} names in a server's headers and env.
func referencedEnvVars(s apitypes.Server) []string {
	found := map[string]bool{}
	for _, values := range []map[string]string{s.Headers, s.Env} {
		for _, value := range values {
			os.Expand(value, func(name string) string {
				if strings.TrimSpace(name) != "" {
					found[name] = true
				}
				return ""
			})
		}
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func usesOAuth(s apitypes.Server) bool {
	return s.Kind == "mcp" && s.Transport != "stdio" && s.OAuth && strings.TrimSpace(s.Headers["Authorization"]) == ""
}

func needsCredentialCheck(s apitypes.Server) bool {
	return !s.Demo && (len(referencedEnvVars(s)) > 0 || usesOAuth(s) || (s.Kind == "mcp" && s.Transport == "stdio"))
}

const missingEnvMarker = "gateway process environment is missing:"

func missingVarsFromError(text string) []string {
	idx := strings.Index(text, missingEnvMarker)
	if idx < 0 {
		return nil
	}
	rest := strings.TrimSpace(text[idx+len(missingEnvMarker):])
	if i := strings.IndexAny(rest, ";\n"); i >= 0 {
		rest = rest[:i]
	}
	var out []string
	for _, p := range strings.Split(rest, ",") {
		if name := strings.TrimSpace(p); name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

// isCallerSideRejection reports invoke errors caused by the caller (invalid
// arguments, unknown or disabled tool, missing permission or scope), which
// say nothing about the upstream service's health.
func isCallerSideRejection(text string) bool {
	lower := strings.ToLower(strings.TrimSpace(text))
	if lower == "" {
		return false
	}
	for _, marker := range []string{"参数不符合工具 schema", "工具不存在", "工具已禁用", "没有调用权限", "scope_required", "scope_denied", "invalid arguments", "tool not found", "tool is disabled"} {
		if strings.Contains(lower, strings.ToLower(marker)) {
			return true
		}
	}
	return false
}

func invokeEventInfo(ev apitypes.Event) (toolID, detail string) {
	toolID = strings.TrimSpace(ev.Title)
	var payload struct {
		ToolID string `json:"tool_id"`
		Tool   string `json:"tool"`
		Error  string `json:"error"`
	}
	if len(ev.Detail) > 0 && json.Unmarshal(ev.Detail, &payload) == nil {
		if toolID == "" {
			toolID = cmp(payload.ToolID, payload.Tool)
		}
		detail = strings.TrimSpace(payload.Error)
	}
	return toolID, detail
}

func cmp(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

type invokeFailure struct {
	Time   time.Time
	ToolID string
	Detail string
}

// invokeRecord is an invoke event with its detail decoded once.
type invokeRecord struct {
	Time   time.Time
	ToolID string
	Detail string
	Status string
}

// invokeRecords decodes the invoke events of the activity window. Readiness
// consults them per service, so they are parsed once per window.
func invokeRecords(events []apitypes.Event) []invokeRecord {
	var out []invokeRecord
	for _, ev := range events {
		if ev.Kind != "invoke" {
			continue
		}
		toolID, detail := invokeEventInfo(ev)
		if toolID != "" {
			out = append(out, invokeRecord{Time: ev.Time, ToolID: toolID, Detail: detail, Status: ev.Status})
		}
	}
	return out
}

// latestInvokeFailure returns the newest upstream invoke failure of the
// server unless a newer success or passing connection check superseded it.
func latestInvokeFailure(serverID string, toolIDs map[string]bool, invokes []invokeRecord, supersededBefore time.Time) *invokeFailure {
	var latest *invokeRecord
	for i := range invokes {
		rec := &invokes[i]
		if !toolIDs[rec.ToolID] && !strings.HasPrefix(rec.ToolID, serverID+".") {
			continue
		}
		if latest == nil || rec.Time.After(latest.Time) {
			latest = rec
		}
	}
	if latest == nil || latest.Status != "error" {
		return nil
	}
	if !supersededBefore.IsZero() && !latest.Time.After(supersededBefore) {
		return nil
	}
	if isCallerSideRejection(latest.Detail) {
		return nil
	}
	return &invokeFailure{Time: latest.Time, ToolID: latest.ToolID, Detail: cmp(latest.Detail, "upstream call failed")}
}

func clock(t time.Time) string {
	if t.IsZero() {
		return "—"
	}
	return t.Local().Format("Jan 2 15:04")
}

// evaluateReadiness classifies one service from its definition, management
// tools, latest connection check, credential status (nil while loading) and
// the invoke records of the loaded activity window.
func evaluateReadiness(s apitypes.Server, tools []apitypes.Tool, check apitypes.ConnectionCheck, hasCheck bool, creds *apitypes.ServerCredentials, invokes []invokeRecord) readiness {
	if s.Demo {
		return readiness{Kind: readyDemo, Status: "Demo"}
	}
	refs := referencedEnvVars(s)
	credLoaded := creds != nil && len(creds.Credentials) > 0
	var missing []string
	if credLoaded {
		for _, c := range creds.Credentials {
			if !c.Configured && slices.Contains(refs, c.Name) && !slices.Contains(missing, c.Name) {
				missing = append(missing, c.Name)
			}
		}
	}
	toolIDs := make(map[string]bool, len(tools))
	enabled := 0
	for _, t := range tools {
		toolIDs[t.ID] = true
		if t.Enabled {
			enabled++
		}
	}
	passing := hasCheck && check.Status != "" && check.Status != "error"
	var superseded time.Time
	if passing && !check.Stale {
		superseded = check.CheckedAt
	}
	fail := latestInvokeFailure(s.ID, toolIDs, invokes, superseded)
	if !credLoaded && len(refs) > 0 {
		var texts []string
		if hasCheck && check.Status == "error" {
			texts = append(texts, check.Detail, check.Message)
		}
		if fail != nil {
			texts = append(texts, fail.Detail)
		}
		for _, text := range texts {
			for _, v := range missingVarsFromError(text) {
				if slices.Contains(refs, v) && !slices.Contains(missing, v) {
					missing = append(missing, v)
				}
			}
		}
	}
	sort.Strings(missing)

	r := readiness{Refs: refs, MissingVars: missing, Checking: needsCredentialCheck(s) && creds == nil}
	oauthPending := usesOAuth(s) && creds != nil && creds.OAuth != nil && creds.OAuth.Enabled && !creds.OAuth.Authorized
	switch {
	case len(refs) > 0 && len(missing) > 0:
		r.CredSummary = "Missing " + strings.Join(missing, ", ")
	case len(refs) > 0 && credLoaded:
		r.CredSummary = fmt.Sprintf("%d of %d configured", len(refs), len(refs))
	case len(refs) > 0:
		r.CredSummary = fmt.Sprintf("%d referenced", len(refs))
	case usesOAuth(s) && oauthPending:
		r.CredSummary = "OAuth not signed in"
	case usesOAuth(s) && creds != nil && creds.OAuth != nil && creds.OAuth.Authorized:
		r.CredSummary = "OAuth signed in"
	case usesOAuth(s):
		r.CredSummary = "OAuth"
	}
	checkAt := func(prefix string) string { return prefix + " " + clock(check.CheckedAt) }

	switch {
	case !s.Enabled:
		r.Kind, r.Status = readyDisabled, "Disabled"
		if hasCheck {
			r.CheckLabel = checkAt("Last checked") + " · historical"
		}
		if len(missing) > 0 {
			r.Summary = "Missing " + strings.Join(missing, ", ")
		}
	case len(missing) > 0:
		joined := strings.Join(missing, ", ")
		r.Kind, r.Status, r.Action = readyMissingCreds, "Missing credential", actionCreds
		r.Summary = "Missing " + joined
		r.AlertTitle = "Missing credential: " + joined
		r.AlertDetail = "Agent calls to this service fail until the gateway holds " + joined + "."
		if s.Kind == "cli" {
			r.AlertDetail = "The CLI runs inside the gateway process, which needs " + joined + "; a variable in your shell does not reach it."
		}
		if fail != nil {
			r.Summary = fmt.Sprintf("Missing %s · %s failed", joined, fail.ToolID)
		}
		if creds != nil && creds.OAuthUpgrade != nil {
			r.AlertDetail += " Or switch to " + creds.OAuthUpgrade.Title + " (" + safeEndpoint(creds.OAuthUpgrade.Endpoint) + ") with OAuth."
		}
		r.CheckLabel = "Not checked"
		if hasCheck {
			r.CheckLabel = checkAt(map[bool]string{true: "Failed", false: "Passed"}[check.Status == "error"])
		}
	case oauthPending:
		r.Kind, r.Status, r.Action = readyOAuthRequired, "OAuth sign-in required", actionOAuth
		r.Summary = "OAuth sign-in required"
		r.AlertTitle = "OAuth sign-in required"
		r.AlertDetail = "Sign in to " + s.Name + " with the headless OAuth flow (o)."
		r.CheckLabel = "Unauthorized"
		if hasCheck && check.Status == "error" {
			r.Status, r.AlertTitle = "OAuth failed", "OAuth sign-in failed"
			r.CheckLabel = checkAt("Failed")
			if d := strings.TrimSpace(check.Detail); d != "" {
				r.AlertDetail = d
			}
		}
	case hasCheck && check.Status == "error":
		r.Kind, r.Status, r.Action = readyConnError, "Connection failed", actionTest
		r.Summary = cmp(strings.TrimSpace(check.Detail), strings.TrimSpace(check.Message))
		r.AlertTitle = cmp(strings.TrimSpace(check.Message), "Connection check failed")
		r.AlertDetail = strings.TrimSpace(check.Detail)
		r.CheckLabel = checkAt("Failed")
	case fail != nil:
		r.Kind, r.Status, r.Action = readyInvokeError, "Calls failing", actionTest
		r.Summary = fail.ToolID + ": " + fail.Detail
		r.AlertTitle = fmt.Sprintf("%s failed at %s", fail.ToolID, clock(fail.Time))
		r.AlertDetail = fail.Detail
		r.CheckLabel = "Not checked"
		if hasCheck {
			r.CheckLabel = checkAt("Passed")
		}
	case !hasCheck || check.Stale:
		r.Kind, r.Status, r.Action = readyUnverified, "Pending check", actionTest
		r.Summary, r.CheckLabel = "Not checked", "Not checked"
		r.AlertTitle, r.AlertDetail = "Not verified", "Run a connection check (t) to verify this service."
		if hasCheck {
			r.Summary = "Definition changed since " + clock(check.CheckedAt)
			r.CheckLabel = checkAt("Stale since")
			r.AlertTitle = "Check is stale"
		}
	case enabled == 0:
		r.Kind, r.Status = readyNoOpenTools, "No open tools"
		r.CheckLabel = checkAt("Passed")
		if len(tools) == 0 {
			r.Summary = "No tools imported"
			r.AlertTitle, r.AlertDetail = "No tools imported", "The connection works but the service exposes no tools yet."
		} else {
			r.Action = actionTools
			r.Summary = fmt.Sprintf("0 of %d tools open", len(tools))
			r.AlertTitle, r.AlertDetail = "No tool is open", "Enable tools in the list below (space) so agents can use this service."
		}
	default:
		r.Kind, r.Status = readyOK, "Ready"
		r.CheckLabel = checkAt("Passed")
		r.Summary = fmt.Sprintf("%d/%d tools", enabled, len(tools))
	}
	return r
}

// serviceRow is one service with its evaluated readiness.
type serviceRow struct {
	Server apitypes.Server
	Tools  []apitypes.Tool
	Ready  readiness
}

// triage evaluates and groups non-demo services: buckets in urgency order,
// names (then IDs) within a bucket.
func triage(servers []apitypes.Server, tools []apitypes.Tool, setup apitypes.SetupStatus, creds map[string]apitypes.ServerCredentials, invokes []invokeRecord) [bucketCount][]serviceRow {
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
		var cred *apitypes.ServerCredentials
		if c, ok := creds[s.ID]; ok {
			cred = &c
		}
		r := evaluateReadiness(s, byServer[s.ID], check, hasCheck, cred, invokes)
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
