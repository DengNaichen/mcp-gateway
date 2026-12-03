package main

import (
	"context"
	"slices"
	"strings"
	"time"

	appstate "gatewaylab/cmd/gateway-desktop/internal/app"
	"gatewaylab/cmd/gateway-desktop/internal/theme"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// logsDecisionApproveIdx is the index of "approve" in logsDecisionValues.
var logsDecisionApproveIdx = slices.Index(logsDecisionValues, "approve")

// approvalsState holds the Logs-page review queue selection and drafts.
type approvalsState struct {
	selectedID string
	notes      map[string]*string
	deciding   string // approval ID with an in-flight decision
}

func (s *approvalsState) note(id string) *string {
	if s.notes == nil {
		s.notes = make(map[string]*string)
	}
	p, ok := s.notes[id]
	if !ok {
		p = new(string)
		s.notes[id] = p
	}
	return p
}

func findApproval(state *apitypes.Bootstrap, id string) (apitypes.Approval, bool) {
	if state == nil || id == "" {
		return apitypes.Approval{}, false
	}
	for _, a := range state.Approvals {
		if a.ID == id {
			return a, true
		}
	}
	return apitypes.Approval{}, false
}

// approvalBlock explains why the current operator cannot decide an approval;
// "" means the decision buttons are live.
func approvalBlock(a apitypes.Approval, now time.Time) string {
	switch {
	case a.Status != appstate.ApprovalStatusPending:
		return i18n.T("approval.block-decided", a.Status)
	case appstate.ApprovalExpired(a, now):
		return i18n.T("approval.block-expired")
	}
	return ""
}

// applyPendingApproval consumes an Overview handoff on the Logs page.
func (u *DesktopUI) applyPendingApproval(st *logsPageState) {
	id, ok := u.Nav.ConsumeApprovalID()
	if !ok {
		return
	}
	st.resetFilters()
	st.decisionIdx = logsDecisionApproveIdx
	st.approvals.selectedID = id
	for _, ev := range u.State.Events {
		if ev.ApprovalID == id {
			st.selectedID = ev.ID
			break
		}
	}
}

func (u *DesktopUI) decideApproval(id string, approve bool, note string) {
	if u.Client == nil {
		return
	}
	st := u.logsState()
	st.approvals.deciding = id
	client := u.Client
	u.RunAsync(func() error {
		defer u.UpdateUI(func() { st.approvals.deciding = "" })
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		req := apitypes.ApprovalDecisionRequest{Note: strings.TrimSpace(note)}
		var err error
		if approve {
			_, err = client.Approve(ctx, id, req)
		} else {
			_, err = client.Deny(ctx, id, req)
		}
		if err != nil {
			return err
		}
		msg := i18n.T("approval.toast-denied", id)
		if approve {
			msg = i18n.T("approval.toast-approved", id)
		}
		u.UpdateUI(func() {
			delete(st.approvals.notes, id)
			u.Toasts.Push(msg)
		})
		return u.RefreshSync()
	})
}

func (u *DesktopUI) renderOverviewApprovalStrip(c *ui.Context) {
	pending := appstate.PendingApprovals(u.State)
	if u.State.PendingApprovals <= 0 || len(pending) == 0 {
		return
	}
	latest := pending[0]
	now := appstate.ApprovalNow()
	theme.ApplyCardElevation(
		ui.Row(c.Key("ov-approval-strip")).
			FillWidth().
			Padding(12, 16).
			Gap(12).
			AlignItems(ui.Center).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(func() {
		theme.SailStatusDot(c, theme.SailWarningInk)
		ui.Text(c, i18n.T("approval.strip-title", u.State.PendingApprovals)).
			FontSize(13).
			FontWeight(600).
			TextColor(theme.SailInkStrong).
			Shrink(0).
			SingleLine()
		ui.Text(c, appstate.ApprovalSourceLine(latest)).
			Grow(1).
			MinWidth(0).
			Font("monospace").
			FontSize(12).
			TextColor(theme.SailInkBody).
			SingleLine()
		ui.Text(c, appstate.ApprovalTTLLabel(latest, now)).
			FontSize(12).
			FontFeatures("tnum").
			TextColor(theme.SailWarningInk).
			Shrink(0).
			SingleLine()
		if theme.SailSmallPrimaryButton(c.Key("ov-approval-go"), i18n.T("approval.strip-go")).Clicked() {
			u.OpenLogsApproval(latest.ID)
		}
	})
}

func (u *DesktopUI) renderLogsApprovalQueue(c *ui.Context, st *logsPageState) {
	pending := appstate.PendingApprovals(u.State)
	if len(pending) == 0 {
		if st.decisionIdx == logsDecisionApproveIdx {
			ui.Text(c, i18n.T("approval.queue-empty")).FontSize(12.5).TextColor(theme.SailInkMuted)
		}
		return
	}
	selected := pending[0]
	for _, a := range pending {
		if a.ID == st.approvals.selectedID {
			selected = a
			break
		}
	}
	st.approvals.selectedID = selected.ID
	now := appstate.ApprovalNow()

	ui.Row(c).FillWidth().AlignItems(ui.Start).Gap(22).Children(func() {
		theme.ApplyCardElevation(
			ui.Column(c.Key("approval-queue-card")).
				Width(376).
				Shrink(0).
				Radius(10).
				Background(theme.SailBgSurface),
		).Clip().Children(func() {
			theme.SailListCardHeader(c, i18n.T("approval.queue-title"), i18n.T("approval.queue-count", len(pending)), nil)
			for i, a := range pending {
				renderApprovalQueueRow(c, st, a, a.ID == selected.ID, i == len(pending)-1, now)
			}
		})
		u.renderApprovalReviewPanel(c, st, selected, now)
	})
}

func renderApprovalQueueRow(c *ui.Context, st *logsPageState, a apitypes.Approval, selected, isLast bool, now time.Time) {
	rowBg := theme.SailBgSurface
	if selected {
		rowBg = theme.SailAccentSoft
	}
	row := ui.ButtonBase(c.Key("approval-row-"+a.ID)).
		Column().
		FillWidth().
		Padding(12, 18).
		Gap(5).
		AlignItems(ui.Stretch).
		Background(rowBg).
		Cursor(ui.CursorPointer)
	if !isLast {
		row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	if row.Hovered() && !selected {
		row.Background(theme.SailBgHover)
	}
	row.Children(func() {
		// Anchor 1: decision dot + source; anchor 3: TTL.
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).MinWidth(0).Children(func() {
				theme.SailStatusDot(c, theme.SailWarningInk)
				ui.Text(c, appstate.ApprovalSourceLine(a)).Font("monospace").FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
			})
			ttlInk := theme.SailWarningInk
			if appstate.ApprovalExpired(a, now) {
				ttlInk = theme.SailDangerInk
			}
			ui.Text(c, appstate.ApprovalTTLLabel(a, now)).FontSize(11).FontFeatures("tnum").TextColor(ttlInk).Shrink(0).SingleLine()
		})
		// Anchor 2: what will run.
		title := a.Summary
		if title == "" {
			title = a.Action
		}
		titleInk := theme.SailInkStrong
		if selected {
			titleInk = theme.SailAccent
		}
		ui.Text(c, title).FontSize(13).FontWeight(500).TextColor(titleInk).SingleLine()
	})
	if row.Clicked() {
		st.approvals.selectedID = a.ID
	}
}

func (u *DesktopUI) renderApprovalReviewPanel(c *ui.Context, st *logsPageState, a apitypes.Approval, now time.Time) {
	block := approvalBlock(a, now)
	busy := st.approvals.deciding == a.ID

	theme.ApplyCardElevation(
		ui.Column(c.Key("approval-review-"+a.ID)).
			Grow(1).
			MinWidth(0).
			Padding(20, 22).
			Gap(16).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).MinWidth(0).Children(func() {
				theme.PolicyEffectBadge(c, "approve")
				ui.Text(c, i18n.T("approval.review-title")).FontSize(15).Bold().TextColor(theme.SailInkStrong).SingleLine()
				ui.Text(c, a.ID).Font("monospace").FontSize(11.5).TextColor(theme.SailInkFaint).Selectable().SingleLine()
			})
			ttlInk := theme.SailWarningInk
			if appstate.ApprovalExpired(a, now) {
				ttlInk = theme.SailDangerInk
			}
			ui.Text(c, appstate.ApprovalTTLLabel(a, now)).FontSize(12.5).FontWeight(600).FontFeatures("tnum").TextColor(ttlInk).Shrink(0).SingleLine()
		})

		if a.Summary != "" {
			ui.Text(c, a.Summary).FontSize(13.5).LineHeight(1.5).TextColor(theme.SailInkStrong).Selectable()
		}
		if args := strings.TrimSpace(a.ArgsRedacted); args != "" {
			theme.SailCodeBlock(c.Key("approval-args-"+a.ID), i18n.T("approval.args"), args, func() {
				u.Notify(i18n.T("approval.args-copied"))
			})
		}

		theme.SailSubtleCard(c, func() {
			ui.Text(c, i18n.T("approval.source")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
			repo := a.RepoName
			if a.RepoID != "" && a.RepoID != repo {
				repo = strings.TrimSpace(repo + " (" + a.RepoID + ")")
			}
			rows := []struct{ key, value string }{
				{"agent", a.Agent},
				{"repo", repo},
				{"service_id", a.ServiceID},
				{"action", a.Action},
				{"rule_id", a.RuleID},
				{"reason", a.Reason},
				{"created_at", a.CreatedAt},
				{"pending_expires_at", a.PendingExpiresAt},
			}
			for _, row := range rows {
				if row.value != "" {
					theme.SailKeyValueRow(c, row.key, row.value, true)
				}
			}
		})

		ui.Text(c, i18n.T("approval.local-mode-hint")).FontSize(12.5).TextColor(theme.SailInkMuted)
		if block != "" {
			ui.Text(c, block).FontSize(12.5).TextColor(theme.SailInkMuted)
		}

		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, i18n.T("approval.note-label")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			theme.SailTextInput(c.Key("approval-note-"+a.ID), st.approvals.note(a.ID)).
				Placeholder(i18n.T("approval.note-placeholder")).
				FillWidth().
				Disabled(block != "" || busy)
		})

		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			disabled := block != "" || busy
			if theme.SailPrimaryButton(c.Key("approval-approve-"+a.ID), i18n.T("approval.approve")).Disabled(disabled).Clicked() && !disabled {
				u.decideApproval(a.ID, true, *st.approvals.note(a.ID))
			}
			if theme.SailDangerButton(c.Key("approval-deny-"+a.ID), i18n.T("approval.deny")).Disabled(disabled).Clicked() && !disabled {
				u.decideApproval(a.ID, false, *st.approvals.note(a.ID))
			}
			if busy {
				ui.Spinner(c).Label(i18n.T("ops.loading"))
			}
		})
	})
}

// renderLogsLinkedApproval shows the approval an audit event is tied to.
func (u *DesktopUI) renderLogsLinkedApproval(c *ui.Context, st *logsPageState, ev apitypes.Event) {
	if ev.ApprovalID == "" {
		return
	}
	a, ok := findApproval(u.State, ev.ApprovalID)
	theme.SailSubtleCard(c, func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("approval.linked-title")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted).SingleLine()
			if ok && a.Status == appstate.ApprovalStatusPending {
				if theme.SailSmallButton(c.Key("logs-linked-approval-"+ev.ID), i18n.T("approval.linked-review")).Clicked() {
					st.approvals.selectedID = a.ID
				}
			}
		})
		if !ok {
			ui.Text(c, i18n.T("approval.linked-missing", ev.ApprovalID)).FontSize(12.5).TextColor(theme.SailInkMuted)
			return
		}
		rows := []struct{ key, value string }{
			{"status", a.Status},
			{"decided_by", a.DecidedBy},
			{"decided_at", a.DecidedAt},
			{"decision_note", a.DecisionNote},
			{"expires_at", a.ExpiresAt},
			{"consumed_at", a.ConsumedAt},
		}
		for _, row := range rows {
			if row.value != "" {
				theme.SailKeyValueRow(c, row.key, row.value, true)
			}
		}
	})
}
