package app

import (
	"cmp"
	"fmt"
	"strings"

	"gatewaylab/cmd/gateway-desktop/internal/telemetry"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

const (
	ReadinessReady         = apitypes.ReadinessReady
	ReadinessDisabled      = apitypes.ReadinessDisabled
	readinessDemo          = apitypes.ReadinessDemo
	ReadinessMissingCreds  = apitypes.ReadinessMissingCredentials
	ReadinessOAuthRequired = apitypes.ReadinessOAuthRequired
	ReadinessConnError     = apitypes.ReadinessConnectionFailed
	ReadinessInvokeError   = apitypes.ReadinessInvokeFailed
	ReadinessUnverified    = apitypes.ReadinessUnverified
	ReadinessNoOpenTools   = apitypes.ReadinessNoOpenTools
)

type serviceCheckDisplay uint8

const (
	CheckDisplayNone serviceCheckDisplay = iota
	CheckDisplaySuccess
	checkDisplaySubtle
	CheckDisplayWarn
	CheckDisplayDanger
)

type ReadinessActionKind = apitypes.ReadinessAction

const (
	ReadinessActionNone           = apitypes.ReadinessNoAction
	ReadinessActionFillCreds      = apitypes.ReadinessFillCredentials
	ReadinessActionOAuthSignIn    = apitypes.ReadinessSignIn
	ReadinessActionProbe          = apitypes.ReadinessTestConnection
	ReadinessActionEnableReadOnly = apitypes.ReadinessOpenReadOnly
)

type ServiceReadiness struct {
	Kind             apitypes.ReadinessStatus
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
	return r.Kind == "" || r.Kind == ReadinessUnverified || r.Kind == ReadinessNoOpenTools
}

// PresentServiceReadiness maps the gateway's status and action to desktop copy.
func PresentServiceReadiness(s apitypes.Server, source apitypes.ServiceReadiness, check apitypes.ConnectionCheck, hasCheck bool) ServiceReadiness {
	r := ServiceReadiness{
		Kind: source.Status, MissingVars: source.MissingVars, AlertAction: source.Action,
	}
	if r.AlertAction == apitypes.ReadinessOpenTools || r.AlertAction == "" {
		r.AlertAction = ReadinessActionNone
	}
	if r.Kind == readinessDemo {
		r.DotColor, r.BadgeTone = theme.SailInkFaint, theme.ToneNeutral
		r.BadgeLabel, r.StatusLabel = i18n.T("common.demo"), i18n.T("readiness.demo.status")
		return r
	}
	for _, credential := range source.Credentials.Credentials {
		r.ReferencedVars = append(r.ReferencedVars, credential.Name)
	}
	joined := strings.Join(r.MissingVars, ", ")
	switch {
	case len(r.MissingVars) > 0:
		r.CredSummary, r.CredDanger = i18n.T("readiness.cred.missing_list", joined), true
	case len(r.ReferencedVars) > 0:
		r.CredSummary = fmt.Sprintf(i18n.T("readiness.cred.ready"), len(r.ReferencedVars), len(r.ReferencedVars))
	case source.Credentials.OAuth != nil && source.Credentials.OAuth.Authorized:
		r.CredSummary = i18n.T("readiness.oauth.authorized")
	case source.Credentials.OAuth != nil:
		r.CredSummary, r.CredDanger = i18n.T("readiness.oauth.unauthorized"), true
	}

	at := telemetry.FormatTime(check.CheckedAt)
	detail := strings.TrimSpace(check.Detail)
	message := strings.TrimSpace(check.Message)
	failedCheck := hasCheck && check.Status == "error"
	switch r.Kind {
	case ReadinessDisabled:
		r.DotColor, r.StatusLabel = theme.SailInkFaint, i18n.T("common.disabled")
		r.OAuthUpgrade = source.Credentials.OAuthUpgrade
		if hasCheck {
			r.CheckLabel, r.CheckDisplay = i18n.T("readiness.check.history", at), checkDisplaySubtle
		}
		if len(r.MissingVars) > 0 {
			r.RowSummary = i18n.T("readiness.cred.disabled_missing", joined)
		}
	case ReadinessMissingCreds:
		r.DotColor, r.BadgeTone, r.AlertTone = theme.SailDangerInk, theme.ToneDanger, theme.ToneDanger
		r.BadgeLabel = i18n.T("common.missing_credentials")
		r.RowSummary = i18n.T("readiness.alert.missing_creds", joined)
		r.CheckLabel, r.CheckDisplay = i18n.T("readiness.check.unchecked"), checkDisplaySubtle
		if failedCheck {
			r.CheckLabel = i18n.T("readiness.check.error_at", at)
		} else if hasCheck {
			r.CheckLabel = i18n.T("readiness.check.passed_at", at)
		}
		r.AlertTitle = i18n.T("readiness.alert.missing_creds_prefix", joined)
		r.AlertDetail = fmt.Sprintf(i18n.T("readiness.cred.detail_missing"), joined)
		if s.Kind == "cli" {
			r.AlertDetail = i18n.T("readiness.cred.detail_missing_cli", joined)
		}
		if fail := source.InvokeFailure; fail != nil {
			r.RowSummary = fmt.Sprintf(i18n.T("readiness.cred.missing_recent_fail"), joined, fail.ToolID)
			r.AlertDetail = fmt.Sprintf(i18n.T("readiness.cred.detail_missing_recent"), joined, fail.ToolID, telemetry.FormatTime(fail.Time))
		}
		r.OAuthUpgrade = source.Credentials.OAuthUpgrade
		if upgrade := r.OAuthUpgrade; upgrade != nil {
			r.AlertDetail = i18n.T("readiness.oauth.detail_upgrade", joined, upgrade.Title, upgrade.Endpoint)
		}
		r.AlertActionLabel = i18n.T("readiness.action.fill_creds")
	case ReadinessOAuthRequired:
		r.DotColor, r.BadgeTone, r.AlertTone = theme.SailWarningInk, theme.ToneWarning, theme.ToneWarning
		r.BadgeLabel = i18n.T("readiness.oauth.status_unauthorized")
		r.RowSummary = i18n.T("readiness.oauth.row_summary")
		r.CredDanger = true
		r.CheckLabel, r.CheckDisplay = i18n.T("readiness.check.unauthorized"), checkDisplaySubtle
		r.AlertTitle = i18n.T("readiness.alert.oauth_required")
		r.AlertDetail = i18n.T("readiness.oauth.detail_required", s.Name)
		if failedCheck && !check.Stale {
			r.DotColor, r.BadgeTone, r.AlertTone = theme.SailDangerInk, theme.ToneDanger, theme.ToneDanger
			r.BadgeLabel = i18n.T("readiness.oauth.status_failed")
			r.CheckLabel, r.CheckDisplay = i18n.T("readiness.check.error_at", at), CheckDisplayDanger
			r.AlertTitle = i18n.T("readiness.alert.oauth_failed")
			if detail != "" {
				r.AlertDetail = i18n.T("readiness.oauth.detail_failed", detail)
			}
		}
		r.AlertActionLabel = i18n.T("readiness.action.oauth_sign_in")
	case ReadinessConnError:
		r.DotColor, r.BadgeTone, r.AlertTone = theme.SailDangerInk, theme.ToneDanger, theme.ToneDanger
		r.BadgeLabel = i18n.T("readiness.conn.error")
		r.RowSummary = cmp.Or(detail, message)
		r.CheckLabel, r.CheckDisplay = i18n.T("readiness.check.error_at", at), CheckDisplayDanger
		r.AlertTitle = cmp.Or(message, i18n.T("readiness.conn.failed_title"))
		r.AlertDetail = detail
		r.AlertActionLabel = i18n.T("readiness.action.retest")
	case ReadinessInvokeError:
		r.DotColor, r.BadgeTone, r.AlertTone = theme.SailDangerInk, theme.ToneDanger, theme.ToneDanger
		r.BadgeLabel = i18n.T("readiness.invoke.failed_badge")
		r.StatusLabel = i18n.T("readiness.invoke.failed_status")
		r.CheckLabel, r.CheckDisplay = i18n.T("readiness.check.unchecked"), checkDisplaySubtle
		if failedCheck {
			r.CheckLabel = i18n.T("readiness.check.error_at", at)
		} else if hasCheck {
			r.CheckLabel = i18n.T("readiness.check.passed_at", at)
		}
		if fail := source.InvokeFailure; fail != nil {
			r.AlertDetail = cmp.Or(fail.Detail, i18n.T("readiness.invoke.failed_default"))
			r.RowSummary = fmt.Sprintf(i18n.T("readiness.invoke.row_summary"), fail.ToolID, r.AlertDetail)
			r.AlertTitle = fmt.Sprintf(i18n.T("readiness.invoke.alert_title"), fail.ToolID, telemetry.FormatTime(fail.Time))
		}
		r.AlertActionLabel = i18n.T("readiness.action.probe_now")
	case ReadinessUnverified, "":
		r.DotColor, r.BadgeTone, r.AlertTone = theme.SailWarningInk, theme.ToneWarning, theme.ToneWarning
		r.BadgeLabel = i18n.T("readiness.unverified.badge")
		r.StatusLabel = i18n.T("readiness.unverified.status")
		r.RowSummary = i18n.T("readiness.unverified.row_summary")
		r.CheckLabel, r.CheckDisplay = i18n.T("readiness.check.unchecked"), checkDisplaySubtle
		r.AlertTitle = i18n.T("readiness.unverified.row_prefix")
		r.AlertDetail = i18n.T("readiness.unverified.alert_detail")
		if hasCheck && check.Stale {
			r.StatusLabel = i18n.T("readiness.stale.status")
			r.RowSummary = fmt.Sprintf(i18n.T("readiness.stale.row_summary"), at)
			r.CheckLabel, r.CheckDisplay = i18n.T("readiness.check.stale_at", at), CheckDisplayWarn
			r.AlertTitle = i18n.T("readiness.stale.alert_title")
			r.AlertDetail = fmt.Sprintf(i18n.T("readiness.stale.alert_detail"), at)
		}
		r.AlertActionLabel = i18n.T("common.test_connection")
	case ReadinessNoOpenTools:
		r.DotColor, r.BadgeTone, r.AlertTone = theme.SailWarningInk, theme.ToneWarning, theme.ToneWarning
		r.BadgeLabel = i18n.T("readiness.no_tools.badge")
		r.RowSummary = fmt.Sprintf(i18n.T("readiness.no_tools.row_summary"), source.ToolCount)
		r.AlertTitle = i18n.T("readiness.no_tools.alert_title")
		r.AlertDetail = i18n.T("readiness.no_tools.alert_detail")
		r.CheckLabel, r.CheckDisplay = at, CheckDisplaySuccess
		if r.AlertAction == ReadinessActionEnableReadOnly {
			r.AlertActionLabel = i18n.T("readiness.action.enable_read_only")
		}
		if source.ToolCount == 0 {
			r.BadgeLabel = i18n.T("readiness.empty_tools.badge")
			r.StatusLabel = i18n.T("readiness.empty_tools.status")
			r.RowSummary = i18n.T("readiness.empty_tools.row_summary")
			r.AlertTitle = i18n.T("readiness.empty_tools.alert_title")
			r.AlertDetail = i18n.T("readiness.empty_tools.alert_detail")
		}
	case ReadinessReady:
		r.DotColor, r.StatusLabel = theme.SailSuccessInk, i18n.T("readiness.ready.status")
		r.CheckLabel, r.CheckDisplay = at, CheckDisplaySuccess
	}
	r.StatusLabel = cmp.Or(r.StatusLabel, r.BadgeLabel)
	return r
}
