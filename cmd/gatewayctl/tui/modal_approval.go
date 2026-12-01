package tui

import (
	"context"
	"net/http"
	"strings"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"

	"gatewaylab/internal/apitypes"
)

// approvalModal decides one pending approval. The note field starts focused;
// Enter posts the named decision once. When the local TTL runs out the
// action disables itself; on a conflict, expiry or a lost response the
// authoritative record is read back before anything is enabled again.
type approvalModal struct {
	modalBase
	approval    apitypes.Approval
	approve     bool
	note        textinput.Model
	submitting  bool
	reconciling bool
	// uncertain: a decision may have been recorded but the authoritative
	// record could not be read back. Nothing is enabled until it is.
	uncertain bool
	err       string
}

type approvalReconciledMsg struct {
	mid      int
	approval apitypes.Approval
	err      error
}

func (m approvalReconciledMsg) modalID() int { return m.mid }

func (m *Model) openApprovalModal(a apitypes.Approval, approve bool) tea.Cmd {
	if !m.guardWrite() {
		return nil
	}
	if _, expired := ttlLabel(a.PendingExpiresAt, m.now()); expired || a.Status != "pending" {
		m.flash("This approval is no longer pending", true)
		return m.fetchSlot(slotApprovals)
	}
	note := newInput()
	note.Prompt = "Note  "
	note.Placeholder = "optional"
	note.CharLimit = 500
	open := m.openModal(func(id int) modal {
		return &approvalModal{modalBase: modalBase{id}, approval: a, approve: approve, note: note}
	})
	am := m.modal.(*approvalModal)
	return tea.Batch(open, am.note.Focus())
}

func (a *approvalModal) verb() string {
	if a.approve {
		return "Approve"
	}
	return "Deny"
}

func (a *approvalModal) actionable(m *Model) bool {
	_, expired := ttlLabel(a.approval.PendingExpiresAt, m.now())
	return a.approval.Status == "pending" && !expired && !a.submitting && !a.reconciling && !a.uncertain
}

// readBack reads the authoritative approval record.
func (a *approvalModal) readBack(m *Model) tea.Cmd {
	a.reconciling = true
	id, mid, api, ctx := a.approval.ID, a.mid, m.api, m.ctx
	return func() tea.Msg {
		got, err := api.GetApproval(ctx, id)
		return approvalReconciledMsg{mid: mid, approval: got, err: err}
	}
}

func (a *approvalModal) Update(m *Model, msg tea.Msg) tea.Cmd {
	switch msg := msg.(type) {
	case approvalReconciledMsg:
		a.reconciling = false
		if msg.err != nil {
			// The earlier decision may have been recorded: stay disabled.
			a.uncertain = true
			a.err = "Could not read the approval back: " + errText(msg.err) + " — ctrl+r reads it again"
			return nil
		}
		a.uncertain = false
		a.approval = msg.approval
		m.upsertApproval(msg.approval)
		return nil
	case tea.KeyMsg:
		switch msg.Type {
		case tea.KeyEsc:
			m.closeModal()
			return tea.Batch(m.fetchSlot(slotApprovals), m.fetchSlot(slotEvents))
		case tea.KeyCtrlR:
			if a.uncertain && !a.reconciling {
				a.err = ""
				return a.readBack(m)
			}
			return nil
		case tea.KeyEnter:
			return a.submit(m)
		case tea.KeyTab, tea.KeyShiftTab:
			if !a.submitting {
				a.approve = !a.approve
			}
			return nil
		}
		if a.submitting {
			return nil
		}
		var cmd tea.Cmd
		a.note, cmd = a.note.Update(msg)
		return cmd
	}
	return nil
}

func (a *approvalModal) submit(m *Model) tea.Cmd {
	if !a.actionable(m) {
		return nil
	}
	id, approve, mid := a.approval.ID, a.approve, a.mid
	req := apitypes.ApprovalDecisionRequest{Note: strings.TrimSpace(a.note.Value())}
	cmd := m.mutate("approval:"+id, func(ctx context.Context, api GatewayAPI) (any, error) {
		if approve {
			return api.Approve(ctx, id, req)
		}
		return api.Deny(ctx, id, req)
	}, func(m *Model, v any, err error) tea.Cmd {
		refresh := tea.Batch(m.fetchSlot(slotApprovals), m.fetchSlot(slotEvents))
		cur, open := m.modal.(*approvalModal)
		if err == nil {
			got := v.(apitypes.Approval)
			m.upsertApproval(got)
			if open && cur.mid == mid {
				m.closeModal()
			}
			m.flash(map[bool]string{true: "Approved ", false: "Denied "}[approve]+sanitizeLine(got.ServiceID+" "+got.Action)+" · the requester can retry now", false)
			return refresh
		}
		if !open || cur.mid != mid {
			m.flash("Decision failed: "+errText(err), true)
			return refresh
		}
		cur.submitting = false
		status, code := apiStatus(err)
		switch {
		case code == "approval_invalid" || status == http.StatusConflict || status == http.StatusNotFound || status == http.StatusGone:
			cur.err = "Already decided or expired — reading the current state"
		case status == http.StatusForbidden:
			cur.err = "Deciding approvals requires the local admin token or an admin principal"
		default:
			cur.err = "No confirmation (" + errText(err) + ") — reading the current state before retrying"
		}
		return tea.Batch(refresh, cur.readBack(m))
	})
	if cmd != nil {
		a.submitting, a.err = true, ""
	}
	return cmd
}

// upsertApproval replaces an approval in the snapshot by ID.
func (m *Model) upsertApproval(a apitypes.Approval) {
	for i := range m.data.approvals {
		if m.data.approvals[i].ID == a.ID {
			m.data.approvals[i] = a
			return
		}
	}
	if a.Status == "pending" {
		m.data.approvals = append(m.data.approvals, a)
	}
}

func (a *approvalModal) close() { a.note.Reset() }

func (a *approvalModal) View(m *Model, w, _ int) []string {
	t := m.theme
	inner := w - 4
	ap := a.approval
	target := sanitizeLine(strings.TrimSpace(ap.ServiceID + " " + ap.Action))
	ttl, expired := ttlLabel(ap.PendingExpiresAt, m.now())
	access := "read-only"
	if !ap.ReadOnly {
		access = t.pill("RW", false) + " writes"
	}
	body := []string{
		m.kv("Requester", sanitizeLine(strings.Join(nonEmpty(ap.Actor, ap.Agent), " · ")), inner),
		m.kv("Repository", sanitizeLine(cmp(ap.RepoName, ap.RepoID)), inner),
		m.kv("Action", target, inner),
		m.kv("Access", access, inner),
		m.kv("Rule", sanitizeLine(strings.Join(nonEmpty(ap.RuleID, ap.Reason), " · ")), inner),
	}
	if args := sanitizeBlock(ap.ArgsRedacted); args != "" {
		body = append(body, m.theme.Muted.Render("Arguments (redacted)"))
		for i, l := range strings.Split(args, "\n") {
			if i >= 4 {
				body = append(body, t.Faint.Render("  …"))
				break
			}
			body = append(body, t.Code.Render(clip("  "+l, inner)))
		}
	}
	switch {
	case ap.Status != "pending":
		state := "This request is " + sanitizeLine(ap.Status)
		if ap.DecidedBy != "" {
			state += " (by " + sanitizeLine(ap.DecidedBy) + ")"
		}
		if ap.DecisionNote != "" {
			state += ": " + sanitizeLine(ap.DecisionNote)
		}
		body = append(body, "", t.Warning.Render(clip(state, inner)))
	case expired:
		body = append(body, "", t.Danger.Render("Expired — no decision can be recorded"))
	default:
		body = append(body, m.kv("Expires", t.Warning.Render(ttl), inner))
	}
	body = append(body, "", a.note.View())
	if a.submitting {
		body = append(body, "", m.spinner.View()+" Sending "+strings.ToLower(a.verb())+"…")
	}
	if a.reconciling {
		body = append(body, "", m.spinner.View()+" Reading the current state…")
	}
	if a.err != "" {
		body = append(body, "", t.Danger.Render(clip(a.err, inner)))
	}
	verb := a.verb()
	if !a.actionable(m) {
		verb = t.Faint.Render(verb + " (disabled)")
	}
	footer := m.keyHints("enter", verb, "tab", "approve/deny", "esc", "cancel")
	if a.uncertain {
		footer = m.keyHints("ctrl+r", "read the approval again", "esc", "close")
	}
	return m.modalBox(a.verb()+" "+target, body, footer, w)
}
