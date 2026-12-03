package app

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"
	"time"

	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type serviceReadinessKind uint8

const (
	ReadinessReady serviceReadinessKind = iota
	ReadinessDisabled
	readinessDemo
	ReadinessMissingCreds
	ReadinessOAuthRequired
	ReadinessConnError
	ReadinessInvokeError
	ReadinessUnverified
	ReadinessNoOpenTools
)

type serviceCheckDisplay uint8

const (
	CheckDisplayNone serviceCheckDisplay = iota
	CheckDisplaySuccess
	checkDisplaySubtle
	CheckDisplayWarn
	CheckDisplayDanger
)

type ReadinessActionKind uint8

const (
	ReadinessActionNone ReadinessActionKind = iota
	ReadinessActionFillCreds
	ReadinessActionOAuthSignIn
	ReadinessActionProbe
	ReadinessActionEnableReadOnly
)

type serverInvokeFailure struct {
	Time   time.Time
	ToolID string
	Detail string
}

type ServiceReadiness struct {
	Kind             serviceReadinessKind
	DotColor         ui.Color
	BadgeLabel       string
	BadgeTone        theme.BadgeTone
	StatusLabel      string
	RowSummary       string
	ReferencedVars   []string
	MissingVars      []string
	CredSummary      string
	CredDanger       bool
	OAuthUpgrade     *apitypes.OAuthUpgradeInfo
	CheckLabel       string
	CheckDisplay     serviceCheckDisplay
	AlertTone        theme.BadgeTone
	AlertTitle       string
	AlertDetail      string
	AlertAction      ReadinessActionKind
	AlertActionLabel string
}

func (r ServiceReadiness) IsHealthyReady() bool {
	return r.Kind == ReadinessReady
}

func (r ServiceReadiness) HasError() bool {
	return r.Kind == ReadinessMissingCreds || r.Kind == ReadinessOAuthRequired || r.Kind == ReadinessConnError || r.Kind == ReadinessInvokeError
}

func (r ServiceReadiness) NeedsAttention() bool {
	return r.Kind == ReadinessUnverified || r.Kind == ReadinessNoOpenTools
}

// serverReferencedEnvVars extracts sorted unique ${VAR} names referenced by a server's Headers and Env.
func ServerReferencedEnvVars(s apitypes.Server) []string {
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
	if len(found) == 0 {
		return nil
	}
	names := make([]string, 0, len(found))
	for name := range found {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func ServerUsesOAuth(s apitypes.Server) bool {
	return s.Kind == "mcp" && s.Transport != "stdio" && s.OAuth && strings.TrimSpace(s.Headers["Authorization"]) == ""
}

func serverNeedsCredentialCheck(s apitypes.Server) bool {
	if s.Demo {
		return false
	}
	return len(ServerReferencedEnvVars(s)) > 0 || ServerUsesOAuth(s) || (s.Kind == "mcp" && s.Transport == "stdio")
}

func serverRefsSignature(s apitypes.Server) string {
	if !serverNeedsCredentialCheck(s) {
		return ""
	}
	refs := strings.Join(ServerReferencedEnvVars(s), ",")
	return fmt.Sprintf("t=%s|ep=%s|cmd=%s|args=%s|oauth=%v|refs=%s",
		s.Transport, s.Endpoint, s.Command, strings.Join(s.Args, "\x00"), ServerUsesOAuth(s), refs)
}

const missingEnvErrorMarker = "gateway process environment is missing:"

// parseMissingEnvVarsFromError extracts missing variable names from gateway environment errors.
func parseMissingEnvVarsFromError(errText string) []string {
	idx := strings.Index(errText, missingEnvErrorMarker)
	if idx < 0 {
		return nil
	}
	rest := strings.TrimSpace(errText[idx+len(missingEnvErrorMarker):])
	if semi := strings.IndexByte(rest, ';'); semi >= 0 {
		rest = rest[:semi]
	}
	if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
		rest = rest[:nl]
	}
	parts := strings.Split(rest, ",")
	var out []string
	for _, p := range parts {
		name := strings.TrimSpace(p)
		if name != "" && !slices.Contains(out, name) {
			out = append(out, name)
		}
	}
	sort.Strings(out)
	return out
}

func isCallerSideInvokeRejection(errText string) bool {
	lower := strings.ToLower(strings.TrimSpace(errText))
	if lower == "" {
		return false
	}
	callerMarkers := []string{
		"参数不符合工具 schema",
		"工具不存在",
		"工具已禁用",
		"没有调用权限",
		"scope_required",
		"scope_denied",
	}
	for _, m := range callerMarkers {
		if strings.Contains(lower, strings.ToLower(m)) {
			return true
		}
	}
	return false
}

func extractInvokeEventInfo(ev apitypes.Event) (toolID string, errDetail string) {
	toolID = strings.TrimSpace(ev.Title)
	if len(ev.Detail) == 0 {
		return toolID, ""
	}
	var payload struct {
		ToolID string `json:"tool_id"`
		Tool   string `json:"tool"`
		Error  string `json:"error"`
	}
	if err := json.Unmarshal(ev.Detail, &payload); err == nil {
		if toolID == "" {
			if payload.ToolID != "" {
				toolID = payload.ToolID
			} else if payload.Tool != "" {
				toolID = payload.Tool
			}
		}
		errDetail = strings.TrimSpace(payload.Error)
	}
	return toolID, errDetail
}

func eventBelongsToServer(serverID, toolID string, serverToolIDs map[string]bool) bool {
	if toolID == "" {
		return false
	}
	if serverToolIDs[toolID] {
		return true
	}
	return strings.HasPrefix(toolID, serverID+".")
}

// latestServerInvokeFailure returns the most recent invoke error for serverID if and only if
// no newer invoke succeeded and no newer successful connection check superseded it.
func latestServerInvokeFailure(
	serverID string,
	serverToolIDs map[string]bool,
	events []apitypes.Event,
	supersededBefore time.Time,
) *serverInvokeFailure {
	var latest *apitypes.Event
	var latestToolID, latestErr string
	for i := range events {
		ev := &events[i]
		if ev.Kind != "invoke" {
			continue
		}
		toolID, errDetail := extractInvokeEventInfo(*ev)
		if !eventBelongsToServer(serverID, toolID, serverToolIDs) {
			continue
		}
		if latest == nil || ev.Time.After(latest.Time) {
			latest = ev
			latestToolID = toolID
			latestErr = errDetail
		}
	}
	if latest == nil || latest.Status != "error" {
		return nil
	}
	if !supersededBefore.IsZero() && !latest.Time.After(supersededBefore) {
		return nil
	}
	if isCallerSideInvokeRejection(latestErr) {
		return nil
	}
	if latestErr == "" {
		latestErr = i18n.T("readiness.invoke.failed_default")
	}
	return &serverInvokeFailure{
		Time:   latest.Time,
		ToolID: latestToolID,
		Detail: latestErr,
	}
}

func checkIsPassing(check apitypes.ConnectionCheck, hasCheck bool) bool {
	return hasCheck && check.Status != "" && check.Status != "error"
}

func EvaluateServiceReadiness(
	s apitypes.Server,
	srvTools []apitypes.Tool,
	check apitypes.ConnectionCheck,
	hasCheck bool,
	creds *apitypes.ServerCredentials,
	events []apitypes.Event,
) ServiceReadiness {
	if s.Demo {
		return ServiceReadiness{
			Kind:        readinessDemo,
			DotColor:    theme.SailInkFaint,
			BadgeLabel:  i18n.T("common.demo"),
			BadgeTone:   theme.ToneNeutral,
			StatusLabel: i18n.T("readiness.demo.status"),
		}
	}

	refs := ServerReferencedEnvVars(s)
	var missingVars []string
	credLoaded := creds != nil && len(creds.Credentials) > 0
	if credLoaded {
		for _, c := range creds.Credentials {
			if !c.Configured && slices.Contains(refs, c.Name) && !slices.Contains(missingVars, c.Name) {
				missingVars = append(missingVars, c.Name)
			}
		}
	}

	toolIDs := make(map[string]bool, len(srvTools))
	enabledTools := 0
	for _, t := range srvTools {
		toolIDs[t.ID] = true
		if t.Enabled {
			enabledTools++
		}
	}

	var supersededBefore time.Time
	if checkIsPassing(check, hasCheck) && !check.Stale {
		supersededBefore = check.CheckedAt
	}
	invFail := latestServerInvokeFailure(s.ID, toolIDs, events, supersededBefore)

	// If ServerCredentials hasn't loaded yet, still catch missing env vars reported by check or invoke errors
	// when they belong to this server's current referenced variables.
	if !credLoaded && len(refs) > 0 {
		var errCandidates []string
		if hasCheck && check.Status == "error" {
			errCandidates = append(errCandidates, check.Detail, check.Message)
		}
		if invFail != nil {
			errCandidates = append(errCandidates, invFail.Detail)
		}
		for _, text := range errCandidates {
			for _, v := range parseMissingEnvVarsFromError(text) {
				if slices.Contains(refs, v) && !slices.Contains(missingVars, v) {
					missingVars = append(missingVars, v)
				}
			}
		}
	}
	sort.Strings(missingVars)

	credSummary := ""
	credDanger := false
	var oauthUpgrade *apitypes.OAuthUpgradeInfo
	if creds != nil {
		oauthUpgrade = creds.OAuthUpgrade
	}
	if len(refs) > 0 {
		switch {
		case len(missingVars) > 0:
			credSummary = i18n.T("readiness.cred.missing_list", strings.Join(missingVars, ", "))
			credDanger = true
		case credLoaded:
			credSummary = fmt.Sprintf(i18n.T("readiness.cred.ready"), len(refs), len(refs))
		default:
			credSummary = fmt.Sprintf(i18n.T("readiness.cred.referenced"), len(refs))
		}
	} else if ServerUsesOAuth(s) {
		if creds != nil && creds.OAuth != nil && creds.OAuth.Enabled {
			if creds.OAuth.Authorized {
				credSummary = i18n.T("readiness.oauth.authorized")
			} else {
				credSummary = i18n.T("readiness.oauth.unauthorized")
				credDanger = true
			}
		} else {
			credSummary = i18n.T("readiness.oauth.enabled")
		}
	}

	if !s.Enabled {
		chkLabel := ""
		chkDisp := CheckDisplayNone
		if hasCheck {
			chkLabel = i18n.T("readiness.check.history", telemetry.FormatTime(check.CheckedAt))
			chkDisp = checkDisplaySubtle
		}
		rowSum := ""
		if len(missingVars) > 0 {
			rowSum = i18n.T("readiness.cred.disabled_missing", strings.Join(missingVars, ", "))
		}
		return ServiceReadiness{
			Kind:           ReadinessDisabled,
			DotColor:       theme.SailInkFaint,
			StatusLabel:    i18n.T("common.disabled"),
			RowSummary:     rowSum,
			ReferencedVars: refs,
			MissingVars:    missingVars,
			CredSummary:    credSummary,
			CredDanger:     credDanger,
			OAuthUpgrade:   oauthUpgrade,
			CheckLabel:     chkLabel,
			CheckDisplay:   chkDisp,
		}
	}

	// 1. Missing referenced credentials.
	if len(missingVars) > 0 {
		joined := strings.Join(missingVars, ", ")
		chkLabel := i18n.T("readiness.check.unchecked")
		if hasCheck {
			if check.Status == "error" {
				chkLabel = i18n.T("readiness.check.error_at", telemetry.FormatTime(check.CheckedAt))
			} else {
				chkLabel = i18n.T("readiness.check.passed_at", telemetry.FormatTime(check.CheckedAt))
			}
		}
		rowSummary := i18n.T("readiness.alert.missing_creds", joined)
		detailMsg := fmt.Sprintf(
			i18n.T("readiness.cred.detail_missing"),
			joined,
		)
		if s.Kind == "cli" {
			detailMsg = i18n.T("readiness.cred.detail_missing_cli", joined)
		}
		if invFail != nil {
			rowSummary = fmt.Sprintf(i18n.T("readiness.cred.missing_recent_fail"), joined, invFail.ToolID)
			detailMsg = fmt.Sprintf(
				i18n.T("readiness.cred.detail_missing_recent"),
				joined,
				invFail.ToolID,
				telemetry.FormatTime(invFail.Time),
			)
		}
		if oauthUpgrade != nil {
			detailMsg = i18n.T(
				"readiness.oauth.detail_upgrade",
				joined,
				oauthUpgrade.Title,
				oauthUpgrade.Endpoint,
			)
		}
		return ServiceReadiness{
			Kind:             ReadinessMissingCreds,
			DotColor:         theme.SailDangerInk,
			BadgeLabel:       i18n.T("common.missing_credentials"),
			BadgeTone:        theme.ToneDanger,
			StatusLabel:      i18n.T("common.missing_credentials"),
			RowSummary:       rowSummary,
			ReferencedVars:   refs,
			MissingVars:      missingVars,
			CredSummary:      credSummary,
			CredDanger:       true,
			OAuthUpgrade:     oauthUpgrade,
			CheckLabel:       chkLabel,
			CheckDisplay:     checkDisplaySubtle,
			AlertTone:        theme.ToneDanger,
			AlertTitle:       i18n.T("readiness.alert.missing_creds_prefix", joined),
			AlertDetail:      detailMsg,
			AlertAction:      ReadinessActionFillCreds,
			AlertActionLabel: i18n.T("readiness.action.fill_creds"),
		}
	}

	// 1b. OAuth enabled on remote HTTP MCP but not authorized yet.
	if ServerUsesOAuth(s) && creds != nil && creds.OAuth != nil && creds.OAuth.Enabled && !creds.OAuth.Authorized {
		dot := theme.SailWarningInk
		tone := theme.ToneWarning
		badge := i18n.T("readiness.oauth.status_unauthorized")
		chkLabel := i18n.T("readiness.check.unauthorized")
		chkDisp := checkDisplaySubtle
		alertTitle := i18n.T("readiness.alert.oauth_required")
		alertDetail := i18n.T("readiness.oauth.detail_required", s.Name)
		if hasCheck && check.Status == "error" {
			dot = theme.SailDangerInk
			tone = theme.ToneDanger
			badge = i18n.T("readiness.oauth.status_failed")
			chkLabel = i18n.T("readiness.check.error_at", telemetry.FormatTime(check.CheckedAt))
			chkDisp = CheckDisplayDanger
			alertTitle = i18n.T("readiness.alert.oauth_failed")
			if strings.TrimSpace(check.Detail) != "" {
				alertDetail = i18n.T("readiness.oauth.detail_failed", strings.TrimSpace(check.Detail))
			}
		}
		return ServiceReadiness{
			Kind:             ReadinessOAuthRequired,
			DotColor:         dot,
			BadgeLabel:       badge,
			BadgeTone:        tone,
			StatusLabel:      badge,
			RowSummary:       i18n.T("readiness.oauth.row_summary"),
			ReferencedVars:   refs,
			CredSummary:      credSummary,
			CredDanger:       true,
			CheckLabel:       chkLabel,
			CheckDisplay:     chkDisp,
			AlertTone:        tone,
			AlertTitle:       alertTitle,
			AlertDetail:      alertDetail,
			AlertAction:      ReadinessActionOAuthSignIn,
			AlertActionLabel: i18n.T("readiness.action.oauth_sign_in"),
		}
	}

	// 2. Active connection check failed.
	if hasCheck && check.Status == "error" {
		summary := strings.TrimSpace(check.Detail)
		if summary == "" {
			summary = strings.TrimSpace(check.Message)
		}
		title := strings.TrimSpace(check.Message)
		if title == "" {
			title = i18n.T("readiness.conn.failed_title")
		}
		return ServiceReadiness{
			Kind:             ReadinessConnError,
			DotColor:         theme.SailDangerInk,
			BadgeLabel:       i18n.T("readiness.conn.error"),
			BadgeTone:        theme.ToneDanger,
			StatusLabel:      i18n.T("readiness.conn.error"),
			RowSummary:       summary,
			ReferencedVars:   refs,
			CredSummary:      credSummary,
			CheckLabel:       i18n.T("readiness.check.error_at", telemetry.FormatTime(check.CheckedAt)),
			CheckDisplay:     CheckDisplayDanger,
			AlertTone:        theme.ToneDanger,
			AlertTitle:       title,
			AlertDetail:      strings.TrimSpace(check.Detail),
			AlertAction:      ReadinessActionProbe,
			AlertActionLabel: i18n.T("readiness.action.retest"),
		}
	}

	// 3. Runtime invoke failed after last passing check (or with no check).
	if invFail != nil {
		chkLabel := i18n.T("readiness.check.unchecked")
		if hasCheck {
			chkLabel = i18n.T("readiness.check.passed_at", telemetry.FormatTime(check.CheckedAt))
		}
		return ServiceReadiness{
			Kind:             ReadinessInvokeError,
			DotColor:         theme.SailDangerInk,
			BadgeLabel:       i18n.T("readiness.invoke.failed_badge"),
			BadgeTone:        theme.ToneDanger,
			StatusLabel:      i18n.T("readiness.invoke.failed_status"),
			RowSummary:       fmt.Sprintf(i18n.T("readiness.invoke.row_summary"), invFail.ToolID, invFail.Detail),
			ReferencedVars:   refs,
			CredSummary:      credSummary,
			CheckLabel:       chkLabel,
			CheckDisplay:     checkDisplaySubtle,
			AlertTone:        theme.ToneDanger,
			AlertTitle:       fmt.Sprintf(i18n.T("readiness.invoke.alert_title"), invFail.ToolID, telemetry.FormatTime(invFail.Time)),
			AlertDetail:      invFail.Detail,
			AlertAction:      ReadinessActionProbe,
			AlertActionLabel: i18n.T("readiness.action.probe_now"),
		}
	}

	// 4. Never checked or connection/credential fingerprint changed (Stale).
	if !hasCheck || check.Stale {
		if hasCheck && check.Stale {
			return ServiceReadiness{
				Kind:             ReadinessUnverified,
				DotColor:         theme.SailWarningInk,
				BadgeLabel:       i18n.T("readiness.unverified.badge"),
				BadgeTone:        theme.ToneWarning,
				StatusLabel:      i18n.T("readiness.stale.status"),
				RowSummary:       fmt.Sprintf(i18n.T("readiness.stale.row_summary"), telemetry.FormatTime(check.CheckedAt)),
				ReferencedVars:   refs,
				CredSummary:      credSummary,
				CheckLabel:       i18n.T("readiness.check.stale_at", telemetry.FormatTime(check.CheckedAt)),
				CheckDisplay:     CheckDisplayWarn,
				AlertTone:        theme.ToneWarning,
				AlertTitle:       i18n.T("readiness.stale.alert_title"),
				AlertDetail:      fmt.Sprintf(i18n.T("readiness.stale.alert_detail"), telemetry.FormatTime(check.CheckedAt)),
				AlertAction:      ReadinessActionProbe,
				AlertActionLabel: i18n.T("common.test_connection"),
			}
		}
		return ServiceReadiness{
			Kind:             ReadinessUnverified,
			DotColor:         theme.SailWarningInk,
			BadgeLabel:       i18n.T("readiness.unverified.badge"),
			BadgeTone:        theme.ToneWarning,
			StatusLabel:      i18n.T("readiness.unverified.status"),
			RowSummary:       i18n.T("readiness.unverified.row_summary"),
			ReferencedVars:   refs,
			CredSummary:      credSummary,
			CheckLabel:       i18n.T("readiness.check.unchecked"),
			CheckDisplay:     checkDisplaySubtle,
			AlertTone:        theme.ToneWarning,
			AlertTitle:       i18n.T("readiness.unverified.row_prefix"),
			AlertDetail:      i18n.T("readiness.unverified.alert_detail"),
			AlertAction:      ReadinessActionProbe,
			AlertActionLabel: i18n.T("common.test_connection"),
		}
	}

	// 5. Verified connection, but 0 open tools in whitelist.
	if enabledTools == 0 {
		badge := i18n.T("readiness.no_tools.badge")
		statusLbl := i18n.T("readiness.no_tools.badge")
		rowSum := fmt.Sprintf(i18n.T("readiness.no_tools.row_summary"), len(srvTools))
		alertTitle := i18n.T("readiness.no_tools.alert_title")
		alertDetail := i18n.T("readiness.no_tools.alert_detail")
		action := ReadinessActionEnableReadOnly
		actionLbl := i18n.T("readiness.action.enable_read_only")
		if len(srvTools) == 0 {
			badge = i18n.T("readiness.empty_tools.badge")
			statusLbl = i18n.T("readiness.empty_tools.status")
			rowSum = i18n.T("readiness.empty_tools.row_summary")
			alertTitle = i18n.T("readiness.empty_tools.alert_title")
			alertDetail = i18n.T("readiness.empty_tools.alert_detail")
			action = ReadinessActionNone
			actionLbl = ""
		}
		return ServiceReadiness{
			Kind:             ReadinessNoOpenTools,
			DotColor:         theme.SailWarningInk,
			BadgeLabel:       badge,
			BadgeTone:        theme.ToneWarning,
			StatusLabel:      statusLbl,
			RowSummary:       rowSum,
			ReferencedVars:   refs,
			CredSummary:      credSummary,
			CheckLabel:       telemetry.FormatTime(check.CheckedAt),
			CheckDisplay:     CheckDisplaySuccess,
			AlertTone:        theme.ToneWarning,
			AlertTitle:       alertTitle,
			AlertDetail:      alertDetail,
			AlertAction:      action,
			AlertActionLabel: actionLbl,
		}
	}

	// 6. Truly Ready!
	return ServiceReadiness{
		Kind:           ReadinessReady,
		DotColor:       theme.SailSuccessInk,
		StatusLabel:    i18n.T("readiness.ready.status"),
		ReferencedVars: refs,
		CredSummary:    credSummary,
		CheckLabel:     telemetry.FormatTime(check.CheckedAt),
		CheckDisplay:   CheckDisplaySuccess,
	}
}

// fetchReferencedServerCredentials loads credential availability metadata (without secret values)
// for every non-demo server that references ${ENV_VAR} placeholders.
func (u *Core) fetchReferencedServerCredentials(ctx context.Context, servers []apitypes.Server) map[string]apitypes.ServerCredentials {
	if u.Client == nil {
		return nil
	}
	out := map[string]apitypes.ServerCredentials{}
	for _, s := range servers {
		if !serverNeedsCredentialCheck(s) {
			continue
		}
		cred, err := u.Client.ServerCredentials(ctx, s.ID)
		if err != nil {
			continue
		}
		out[s.ID] = cred
	}
	return out
}

type serverCredentialEntry struct {
	creds apitypes.ServerCredentials
	sig   string
}

// serverCredentialCache tracks fetched credential metadata per server along
// with its referenced-env signature and in-flight fetch state.
type serverCredentialCache struct {
	entries map[string]serverCredentialEntry
	busy    map[string]bool
}

func (c *serverCredentialCache) applySnapshot(servers []apitypes.Server, fetched map[string]apitypes.ServerCredentials) {
	if c.entries == nil {
		c.entries = map[string]serverCredentialEntry{}
	}
	active := map[string]bool{}
	for _, s := range servers {
		sig := serverRefsSignature(s)
		if s.Demo || sig == "" {
			continue
		}
		active[s.ID] = true
		if cred, ok := fetched[s.ID]; ok {
			c.entries[s.ID] = serverCredentialEntry{creds: cred, sig: sig}
		}
	}
	for id := range c.entries {
		if !active[id] {
			delete(c.entries, id)
		}
	}
}

func (c *serverCredentialCache) get(serverID, sig string) (apitypes.ServerCredentials, bool) {
	entry, ok := c.entries[serverID]
	if !ok || entry.sig != sig {
		return apitypes.ServerCredentials{}, false
	}
	return entry.creds, true
}

func (c *serverCredentialCache) beginFetch(serverID, sig string) bool {
	if _, ok := c.get(serverID, sig); ok {
		return false
	}
	if c.busy == nil {
		c.busy = map[string]bool{}
	}
	if c.busy[serverID] {
		return false
	}
	c.busy[serverID] = true
	return true
}

func (c *serverCredentialCache) finishFetch(serverID, sig string, cred *apitypes.ServerCredentials) {
	delete(c.busy, serverID)
	if cred == nil {
		return
	}
	if c.entries == nil {
		c.entries = map[string]serverCredentialEntry{}
	}
	c.entries[serverID] = serverCredentialEntry{creds: *cred, sig: sig}
}

func (u *Core) ApplyServerCredentialsSnapshot(servers []apitypes.Server, fetched map[string]apitypes.ServerCredentials) {
	u.credCache.applySnapshot(servers, fetched)
	if u.SelectedCredentials == nil || u.SelectedCredentials.CredentialServerID == "" {
		return
	}
	if cred, ok := fetched[u.SelectedCredentials.CredentialServerID]; ok {
		for _, s := range servers {
			if s.ID == u.SelectedCredentials.CredentialServerID && !s.Demo && serverRefsSignature(s) != "" {
				u.SelectedCredentials.CredentialState = cred
				break
			}
		}
	}
}

func (u *Core) CachedServerCredentials(s apitypes.Server) *apitypes.ServerCredentials {
	sig := serverRefsSignature(s)
	if s.Demo || sig == "" {
		return nil
	}
	if cred, ok := u.credCache.get(s.ID, sig); ok {
		return &cred
	}
	if u.SelectedCredentials != nil && u.SelectedCredentials.CredentialServerID == s.ID &&
		(len(u.SelectedCredentials.CredentialState.Credentials) > 0 || u.SelectedCredentials.CredentialState.OAuth != nil || u.SelectedCredentials.CredentialState.OAuthUpgrade != nil) {
		copyCred := u.SelectedCredentials.CredentialState
		return &copyCred
	}
	return nil
}

// ensureServerCredentialsLoaded lazily fetches credential metadata when u.State was hydrated
// without going through Refresh/RefreshSync (or after server config edits).
func (u *Core) ensureServerCredentialsLoaded(s apitypes.Server) {
	sig := serverRefsSignature(s)
	if u.Client == nil || s.Demo || sig == "" {
		return
	}
	if !u.credCache.beginFetch(s.ID, sig) {
		return
	}
	serverID := s.ID
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		cred, err := u.Client.ServerCredentials(ctx, serverID)
		if err != nil {
			u.UpdateUI(func() {
				u.credCache.finishFetch(serverID, sig, nil)
			})
			if apiclient.IsUnauthorized(err) {
				return err
			}
			return nil
		}
		u.UpdateUI(func() {
			u.credCache.finishFetch(serverID, sig, &cred)
			if u.SelectedCredentials != nil && u.SelectedCredentials.CredentialServerID == serverID {
				u.SelectedCredentials.CredentialState = cred
			}
		})
		return nil
	})
}

func (u *Core) ReadinessForServer(s apitypes.Server, srvTools []apitypes.Tool) ServiceReadiness {
	var check apitypes.ConnectionCheck
	hasCheck := false
	var events []apitypes.Event
	if u.State != nil {
		check, hasCheck = u.State.Setup.SourceChecks[s.ID]
		events = u.State.Events
	}
	u.ensureServerCredentialsLoaded(s)
	return EvaluateServiceReadiness(s, srvTools, check, hasCheck, u.CachedServerCredentials(s), events)
}

func RenderReadinessActionBanner(c *ui.Context, keyPrefix string, r ServiceReadiness, busy bool, onAction func(), onSwitchOAuth func(apitypes.OAuthUpgradeInfo)) {
	if r.AlertTitle == "" && r.AlertDetail == "" {
		return
	}
	tc := theme.ColorsForTone(r.AlertTone)
	ui.Row(c).
		FillWidth().
		Padding(12, 16).
		Gap(14).
		Radius(8).
		Background(tc.Bg).
		Border(1, tc.Border).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
				if r.AlertTitle != "" {
					ui.Text(c, r.AlertTitle).FontSize(12.5).FontWeight(600).TextColor(tc.Ink).Selectable()
				}
				if r.AlertDetail != "" {
					ui.Text(c, r.AlertDetail).FontSize(12).LineHeight(1.45).TextColor(tc.Ink).Selectable()
				}
			})
			ui.Row(c).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
				if r.OAuthUpgrade != nil && onSwitchOAuth != nil {
					if theme.SailPrimaryButton(c.Key(keyPrefix+"-oauth-switch"), i18n.T("readiness.action.switch_oauth")).
						Padding(5, 11).
						FontSize(12).
						Disabled(busy).
						Shrink(0).
						Clicked() {
						onSwitchOAuth(*r.OAuthUpgrade)
					}
				}
				if r.AlertAction != ReadinessActionNone && r.AlertActionLabel != "" && onAction != nil {
					if r.AlertTone == theme.ToneDanger && r.OAuthUpgrade == nil {
						if theme.SailPrimaryButton(c.Key(keyPrefix+"-act"), r.AlertActionLabel).
							Padding(5, 11).
							FontSize(12).
							Disabled(busy).
							Shrink(0).
							Clicked() {
							onAction()
						}
					} else {
						if theme.SailSmallButton(c.Key(keyPrefix+"-act"), r.AlertActionLabel).
							Disabled(busy).
							Shrink(0).
							Clicked() {
							onAction()
						}
					}
				}
			})
		})
}

// serviceTriageBucket groups the readiness kinds into the four buckets the
// services list sorts and filters by, ordered by how urgently they need action.
type ServiceTriageBucket uint8

const (
	TriageAttention ServiceTriageBucket = iota
	TriagePending
	TriageReady
	TriageDisabled
	TriageBucketCount
)

// triageBucketLabelKeys lists the label keys per triage bucket in bucket order.
var triageBucketLabelKeys = [TriageBucketCount]string{
	"readiness.bucket.attention",
	"readiness.unverified.badge",
	"readiness.ready.status",
	"common.disabled",
}

func (b ServiceTriageBucket) Label() string { return i18n.T(triageBucketLabelKeys[b]) }

func (r ServiceReadiness) TriageBucket() ServiceTriageBucket {
	switch {
	case r.Kind == ReadinessDisabled || r.Kind == readinessDemo:
		return TriageDisabled
	case r.HasError():
		return TriageAttention
	case r.NeedsAttention():
		return TriagePending
	default:
		return TriageReady
	}
}

// RowAction is the single in-row fix offered by the services list, or
// readinessActionNone when the service needs nothing.
func (r ServiceReadiness) RowAction() (ReadinessActionKind, string) {
	switch r.Kind {
	case ReadinessMissingCreds:
		return ReadinessActionFillCreds, i18n.T("readiness.row_action.fill_creds")
	case ReadinessOAuthRequired:
		return ReadinessActionOAuthSignIn, i18n.T("readiness.row_action.oauth_sign_in")
	case ReadinessConnError, ReadinessInvokeError:
		return ReadinessActionProbe, i18n.T("readiness.row_action.retest")
	case ReadinessUnverified:
		return ReadinessActionProbe, i18n.T("common.test_connection")
	case ReadinessNoOpenTools:
		if r.AlertAction == ReadinessActionEnableReadOnly {
			return ReadinessActionEnableReadOnly, i18n.T("readiness.row_action.enable_read_only")
		}
	}
	return ReadinessActionNone, ""
}

// Probeable reports whether a bulk "test all" should include this service.
func (r ServiceReadiness) Probeable() bool {
	return r.Kind == ReadinessUnverified || r.Kind == ReadinessConnError || r.Kind == ReadinessInvokeError
}

// servicesNeedingAttention counts real services in the 需处理 bucket.
func (u *Core) ServicesNeedingAttention() int {
	if u.State == nil {
		return 0
	}
	toolsByServer := map[string][]apitypes.Tool{}
	for _, t := range u.State.Registry.Tools {
		toolsByServer[t.ServerID] = append(toolsByServer[t.ServerID], t)
	}
	n := 0
	for _, s := range u.State.Registry.Servers {
		if s.Demo {
			continue
		}
		if u.ReadinessForServer(s, toolsByServer[s.ID]).TriageBucket() == TriageAttention {
			n++
		}
	}
	return n
}
