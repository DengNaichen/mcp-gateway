package playground

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// pgPolicyState holds the tool, repository and result of a policy simulation.
type pgPolicyState struct {
	ToolID    string
	RepoLabel string

	evaluating bool
	err        string
	result     *apitypes.PolicyEvaluateResult
}

func (st *PlaygroundState) PolicyState() *pgPolicyState {
	if st.policy == nil {
		st.policy = &pgPolicyState{}
	}
	return st.policy
}

// pgPolicyToolOptions lists enabled tools of real services; the selected
// tool falls back to the first option when it disappears.
func pgPolicyToolOptions(state *apitypes.Bootstrap, ps *pgPolicyState) []string {
	enabledServers := make(map[string]bool, len(state.Registry.Servers))
	for _, s := range state.Registry.Servers {
		if s.Enabled && !s.Demo {
			enabledServers[s.ID] = true
		}
	}
	var out []string
	for _, t := range state.Registry.Tools {
		if t.Enabled && enabledServers[t.ServerID] {
			out = append(out, t.ID)
		}
	}
	if len(out) > 0 && !slices.Contains(out, ps.ToolID) {
		ps.ToolID = out[0]
	}
	return out
}

func pgPolicyRequest(ps *pgPolicyState, repoLabelToKey map[string]string) apitypes.PolicyEvaluateRequest {
	return apitypes.PolicyEvaluateRequest{
		ToolID: ps.ToolID,
		RepoID: repoLabelToKey[ps.RepoLabel],
	}
}

func pgPolicyStageLabel(stage string) string {
	switch stage {
	case "availability", "deny", "baseline", "approve", "allow":
		return i18n.T("policy.stage-" + stage)
	default:
		return stage
	}
}

func (u *Page) renderPlaygroundPolicyPanel(c *ui.Context, st *PlaygroundState, state *apitypes.Bootstrap, vm playgroundViewModel) {
	ps := st.PolicyState()
	tools := pgPolicyToolOptions(state, ps)
	if _, ok := vm.repoLabelToKey[ps.RepoLabel]; !ok && len(vm.repoOptions) > 0 {
		ps.RepoLabel = vm.repoOptions[0]
	}

	theme.SailCard(c.Key("pg-policy-card"), func() {
		theme.SailCardTitle(c, i18n.T("policy.sim-title"), i18n.T("policy.sim-subtitle"), nil)

		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			theme.PolicyFormField(c, i18n.T("policy.sim-tool"), func() {
				if len(tools) == 0 {
					ui.Text(c, i18n.T("policy.sim-no-tools")).FontSize(12.5).TextColor(theme.SailInkFaint).SingleLine()
					return
				}
				if theme.SailSelect(c.Key("pg-policy-tool"), &ps.ToolID, tools).MinWidth(200).Changed() {
					ps.result = nil
				}
			})
			theme.PolicyFormField(c, i18n.T("ops.repo-label"), func() {
				if theme.SailSelect(c.Key("pg-policy-repo"), &ps.RepoLabel, vm.repoOptions).MinWidth(156).Changed() {
					ps.result = nil
				}
			})
		})

		ui.Row(c).FillWidth().Justify(ui.End).Children(func() {
			lbl := i18n.T("policy.sim-run")
			if ps.evaluating {
				lbl = i18n.T("policy.sim-running")
			}
			if theme.SailPrimaryButton(c.Key("pg-policy-run"), lbl).
				Disabled(ps.evaluating || ps.ToolID == "" || u.Client == nil).
				Clicked() {
				u.runPlaygroundPolicyEval(ps, pgPolicyRequest(ps, vm.repoLabelToKey))
			}
		})

		if ps.err != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("policy.sim-failed"), ps.err)
		}
		if ps.result != nil {
			renderPlaygroundPolicyResult(c, *ps.result)
		}
	})
}

func renderPlaygroundPolicyResult(c *ui.Context, res apitypes.PolicyEvaluateResult) {
	theme.SailSubtleCard(c, func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Gap(10).AlignItems(ui.Center).MinWidth(0).Children(func() {
				ui.Text(c, i18n.T("policy.sim-verdict")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted).SingleLine()
				theme.PolicyEffectBadge(c, res.Effect)
				if res.RuleID != "" {
					ui.Text(c, res.RuleID).Font("monospace").FontSize(12).TextColor(theme.SailInkBody).Selectable().SingleLine()
				}
			})
		})
		if res.Reason != "" {
			ui.Text(c, res.Reason).FontSize(12.5).LineHeight(1.45).TextColor(theme.SailInkBody).Selectable()
		}

		trace := res.Trace
		if len(trace) == 0 {
			return
		}
		ui.Column(c).FillWidth().Children(func() {
			for i, step := range trace {
				row := ui.Row(c.Key(fmt.Sprintf("pg-policy-step-%d", i))).FillWidth().Padding(8, 0).Gap(10).AlignItems(ui.Center)
				if i < len(trace)-1 {
					row.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
				}
				row.Children(func() {
					dot := theme.SailBorderStrong
					if step.Matched {
						dot = policyEffectInk(step.Effect)
					}
					theme.SailStatusDot(c, dot)
					ui.Text(c, pgPolicyStageLabel(step.Stage)).Width(120).Shrink(0).FontSize(12.5).FontWeight(500).TextColor(theme.SailInkStrong).SingleLine()
					detail := i18n.T("policy.step-pass")
					if step.Matched {
						detail = step.Effect
						if step.RuleID != "" {
							detail += " · " + step.RuleID
						}
					}
					if step.Reason != "" {
						detail += " · " + step.Reason
					}
					ui.Text(c, detail).Grow(1).MinWidth(0).Font("monospace").FontSize(12).TextColor(theme.SailInkMuted).SingleLine().Tooltip(detail)
				})
			}
		})
	})
}

func policyEffectInk(effect string) ui.Color {
	switch effect {
	case "deny":
		return theme.SailDangerInk
	case "approve":
		return theme.SailWarningInk
	default:
		return theme.SailSuccessInk
	}
}

func (u *Page) runPlaygroundPolicyEval(ps *pgPolicyState, req apitypes.PolicyEvaluateRequest) {
	if ps.evaluating || u.Client == nil || req.ToolID == "" {
		return
	}
	ps.evaluating = true
	ps.err = ""
	ps.result = nil
	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		res, err := u.Client.EvaluatePolicy(ctx, req)
		if apiclient.IsUnauthorized(err) {
			u.UpdateUI(func() { ps.evaluating = false })
			return err
		}
		u.UpdateUI(func() {
			ps.evaluating = false
			if err != nil {
				ps.err = err.Error()
				return
			}
			ps.result = &res
		})
		return nil
	})
}
