package logs

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/traces"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderLogsInspectorPane(
	c *ui.Context,
	st *LogsPageState,
	ev apitypes.Event,
	toolByID map[string]apitypes.Tool,
) {
	parsed := appstate.LogsParseEventDetail(ev, toolByID)

	theme.ApplyCardElevation(
		ui.Column(c.Key("logs-inspector-"+ev.ID)).
			Grow(1).
			MinWidth(0).
			Padding(20, 22).
			Gap(18).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(func() {
		u.renderLogsInspectorHeader(c, ev, parsed, toolByID)
		renderLogsInspectorMetrics(c, ev, parsed)
		RenderLogsInspectorAuditCard(c, ev)
		u.renderLogsLinkedApproval(c, st, ev)
		renderLogsInspectorMetaCard(c, parsed)

		if sc := parsed.Scope; sc != nil {
			u.renderLogsScopeCard(c, st, ev.ID, *sc)
		}

		if parsed.Summary != "" {
			theme.SailSubtleCard(c, func() {
				ui.Text(c, parsed.Summary).FontSize(13).LineHeight(1.5).TextColor(theme.SailInkStrong).Selectable()
			})
		}
		if parsed.Question != "" {
			theme.SailAlertBox(c, theme.ToneWarning, i18n.T("ops.needs-context"), parsed.Question)
		}
		if parsed.Error != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("ops.execution-error"), parsed.Error)
		}

		u.renderLogsMatchedToolsCard(c, ev, parsed, toolByID)
		u.renderLogsPayloadViewer(c, st, parsed)
	})
}

func (u *Page) renderLogsInspectorHeader(
	c *ui.Context,
	ev apitypes.Event,
	parsed appstate.LogsParsedDetail,
	toolByID map[string]apitypes.Tool,
) {
	ui.Row(c).FillWidth().AlignItems(ui.Start).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(6).Children(func() {
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				if appstate.LogsIsErrorStatus(ev.Status) {
					theme.SailBadgeDot(c, ev.Status, theme.ToneDanger)
				} else if ev.Status == "needs_context" {
					theme.SailBadgeDot(c, ev.Status, theme.ToneWarning)
				} else {
					theme.SailQuietStatus(c, ev.Status, appstate.LogsStatusDotColor(ev.Status), theme.SailInkStrong)
				}
				ui.Text(c, traces.TraceVerb(ev.Kind)).
					FontSize(12).
					TextColor(theme.SailInkMuted).
					SingleLine()
				ui.Text(c, ev.ID).
					Font("monospace").
					FontSize(11.5).
					TextColor(theme.SailInkFaint).
					Selectable().
					SingleLine()
			})

			titleText := strings.TrimSpace(ev.Title)
			if titleText == "" {
				titleText = ev.ID
			}
			titleElem := ui.Text(c, titleText).
				FontSize(16.5).
				Bold().
				TextColor(theme.SailInkStrong).
				Selectable()
			if ev.Kind == "invoke" {
				titleElem.Font("monospace").FontSize(15.5)
			}
		})

		ui.Row(c).Shrink(0).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
			if req, ok := traces.ReadTraceRequest(ev); ok && u.Traces.HasTrace(req.Trace.Group, req.Trace.Root.ID) {
				if theme.SailSmallButton(c.Key("logs-open-trace-"+ev.ID), i18n.T("ops.trace-open")).Clicked() {
					u.Traces.OpenTrace(req.Trace.Group, req.Trace.Root.ID)
				}
			}
			if ev.Kind == "discover" && strings.TrimSpace(ev.Title) != "" {
				if theme.SailSmallButton(c.Key("logs-replay-"+ev.ID), i18n.T("ops.replay-in-sandbox")).Clicked() {
					if parsed.Scope != nil {
						replayRepo := appstate.LogsResolveReplayRepoKey(u.State, *parsed.Scope)
						u.OpenPlaygroundReplay(ev.Title, replayRepo)
					} else {
						u.OpenPlaygroundReplay(ev.Title)
					}
				}
			}
			if ev.Kind == "invoke" {
				targetToolID := parsed.ToolID
				if targetToolID == "" {
					targetToolID = ev.Title
				}
				if regTool, ok := toolByID[targetToolID]; ok {
					if theme.SailSmallButton(c.Key("logs-jump-cat-"+ev.ID), i18n.T("ops.view-contract")).Clicked() {
						u.OpenServiceTool(regTool.ID, regTool.ServerID)
					}
				}
			}
			if theme.SailSmallButton(c.Key("logs-copy-json-"+ev.ID), i18n.T("ops.copy-json")).Clicked() {
				c.WriteClipboard(parsed.FullEventJSON)
				u.Notify(i18n.T("ops.copied-event-json"))
			}
		})
	})
}

func renderLogsInspectorMetrics(c *ui.Context, ev apitypes.Event, parsed appstate.LogsParsedDetail) {
	ui.Row(c).FillWidth().Wrap().Gap(12).Children(func() {
		theme.LogsMetricTile(c, i18n.T("ops.duration"), fmt.Sprintf("%d ms", ev.DurationMS), "", true)

		tokMain := "—"
		tokSub := ""
		if parsed.PromptTokens != nil || parsed.OutputTokens != nil {
			pt, ot := 0, 0
			if parsed.PromptTokens != nil {
				pt = *parsed.PromptTokens
			}
			if parsed.OutputTokens != nil {
				ot = *parsed.OutputTokens
			}
			tokMain = fmt.Sprintf("%d tok", pt+ot)
			tokSub = fmt.Sprintf("%d in · %d out", pt, ot)
		}
		theme.LogsMetricTile(c, "Token", tokMain, tokSub, true)

		theme.LogsMetricTile(c, i18n.T("ops.time"), telemetry.FormatTime(ev.Time), ev.Time.Local().Format("2006-01-02"), true)
	})
}

func renderLogsInspectorMetaCard(c *ui.Context, parsed appstate.LogsParsedDetail) {
	hasExtraMeta := parsed.Model != "" ||
		parsed.Eligible != nil ||
		len(parsed.Servers) > 0 ||
		parsed.Client != "" ||
		parsed.Method != "" ||
		len(parsed.Fields) > 0
	if !hasExtraMeta {
		return
	}
	theme.SailSubtleCard(c, func() {
		if parsed.Model != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.routing-model"), parsed.Model, true)
		}
		if parsed.Eligible != nil {
			theme.SailKeyValueRow(c, i18n.T("ops.candidate-narrowing"), fmt.Sprintf("%d → %d", *parsed.Eligible, len(parsed.Tools)), true)
		}
		if len(parsed.Servers) > 0 {
			theme.SailKeyValueRow(c, i18n.T("ops.matched-services"), strings.Join(parsed.Servers, ", "), true)
		}
		if parsed.Method != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.protocol-method"), parsed.Method, true)
		}
		if parsed.AgentToolName != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.meta-tool"), parsed.AgentToolName, true)
		}
		if parsed.Client != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.client-label"), parsed.Client, true)
		}
		if len(parsed.Fields) > 0 {
			theme.SailKeyValueRow(c, i18n.T("ops.trimmed-fields"), strings.Join(parsed.Fields, ", "), true)
		}
	})
}

type logsMatchedToolRowProps struct {
	evID           string
	idx            int
	item           appstate.LogsMatchedTool
	isLast         bool
	hasCatalogTool bool
}

func (u *Page) renderLogsMatchedToolsCard(
	c *ui.Context,
	ev apitypes.Event,
	parsed appstate.LogsParsedDetail,
	toolByID map[string]apitypes.Tool,
) {
	if len(parsed.Tools) == 0 {
		if ev.Kind == "discover" && parsed.Error == "" {
			theme.SailSubtleCard(c, func() {
				ui.Text(c, i18n.T("ops.no-candidate-tools")).FontSize(12.5).TextColor(theme.SailInkMuted)
			})
		}
		return
	}

	theme.SailSubtleCard(c, func() {
		ui.Text(c, i18n.T("ops.matched-tools-count", len(parsed.Tools))).
			FontSize(12).
			FontWeight(600).
			TextColor(theme.SailInkMuted)

		ui.Column(c).FillWidth().Children(func() {
			for idx, mt := range parsed.Tools {
				_, exists := toolByID[mt.ID]
				u.renderLogsMatchedToolRow(c, logsMatchedToolRowProps{
					evID:           ev.ID,
					idx:            idx,
					item:           mt,
					isLast:         idx == len(parsed.Tools)-1,
					hasCatalogTool: mt.ID != "" && exists,
				})
			}
		})
	})
}

func (u *Page) renderLogsMatchedToolRow(c *ui.Context, p logsMatchedToolRowProps) {
	item := p.item
	r := ui.Column(c.Key(fmt.Sprintf("logs-hit-%s-%d", p.evID, p.idx))).
		FillWidth().
		Padding(10, 0).
		Gap(4)
	if !p.isLast {
		r.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	r.Children(func() {
		ui.Row(c).FillWidth().Wrap().Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Wrap().Gap(8).AlignItems(ui.Center).Children(func() {
				displayID := item.ID
				if displayID == "" {
					displayID = item.Name
				}
				ui.Text(c, displayID).
					Font("monospace").
					FontSize(12.5).
					FontWeight(600).
					TextColor(theme.SailInkStrong).
					Selectable()

				if item.HasReadOnly && !item.ReadOnly {
					theme.SailBadge(c, i18n.T("ops.write-access"), theme.ToneWarning)
				}
			})

			if p.hasCatalogTool {
				if theme.SailSmallButton(c.Key(fmt.Sprintf("logs-open-tool-%s-%d", p.evID, p.idx)), i18n.T("services.search.open_tool")).Clicked() {
					u.OpenServiceTool(item.ID, item.ServerID)
				}
			}
		})

		if item.Reason != "" {
			ui.Text(c, item.Reason).
				FontSize(12.5).
				LineHeight(1.48).
				TextColor(theme.SailInkBody).
				Selectable()
		} else if item.Description != "" {
			theme.SailDescSummary(c, item.Description, "", 2)
		}
	})
}

func (u *Page) renderLogsPayloadViewer(c *ui.Context, st *LogsPageState, parsed appstate.LogsParsedDetail) {
	label := i18n.T("ops.raw-show")
	if st.showRaw {
		label = i18n.T("ops.raw-hide")
	}
	if theme.SailSmallButton(c.Key("logs-raw-toggle"), label).Clicked() {
		st.showRaw = !st.showRaw
	}
	if !st.showRaw {
		return
	}
	ui.Column(c).FillWidth().Gap(10).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.Start).Children(func() {
			ui.Segmented(c.Key("logs-payload-tab"), &st.payloadTab, i18n.T("ops.raw-event-json"), i18n.T("ops.detail-payload")).
				Label(i18n.T("ops.payload-view"))
		})

		if st.payloadTab == 1 {
			theme.SailCodeBlock(c, "DETAIL PAYLOAD", parsed.DetailJSON, func() {
				u.Notify(i18n.T("ops.copied-detail-payload"))
			})
		} else {
			theme.SailCodeBlock(c, "EVENT TRACE", parsed.FullEventJSON, func() {
				u.Notify(i18n.T("ops.copied-full-event-json"))
			})
		}
	})
}

func logsScopeIsErrorStatus(status string) bool {
	switch status {
	case "scope_required", "scope_invalid", "ambiguous_workspace", "denied", "error":
		return true
	default:
		return false
	}
}

func (u *Page) renderLogsScopeCard(c *ui.Context, st *LogsPageState, evID string, sc appstate.LogsParsedScope) {
	boundRepo := appstate.LogsMatchedBoundRepo(u.State, sc)
	canBind := boundRepo == nil && (sc.RepoID == "" || sc.RepoID == "*") && (sc.Root != "" || sc.GitCommonDir != "")

	theme.SailSubtleCard(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, i18n.T("ops.repo-scope")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted).SingleLine()
				if sc.Status != "" {
					if logsScopeIsErrorStatus(sc.Status) {
						theme.SailBadge(c, sc.Status, theme.ToneDanger)
					} else {
						theme.SailQuietStatus(c, sc.Status, theme.SailSuccessInk, theme.SailInkStrong)
					}
				}
			})

			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				if boundRepo != nil {
					if theme.SailSmallButton(c.Key("logs-open-repo-"+evID), i18n.T("ops.repo-rule")).Clicked() {
						u.OpenRepos(boundRepo.ID)
					}
				} else if canBind {
					bindLbl := i18n.T("ops.bind-this-repo")
					if st.bindingRepo {
						bindLbl = i18n.T("ops.binding")
					}
					if theme.SailSmallButton(c.Key("logs-bind-repo-"+evID), bindLbl).Disabled(st.bindingRepo).Clicked() {
						u.bindRepoFromLogScope(st, sc)
					}
				}
			})
		})

		if sc.Agent != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.calling-client"), fmt.Sprintf("%s (%s)", appstate.AgentDisplayName(sc.Agent), sc.Agent), false)
		}
		repoDisplay := sc.RepoName
		if boundRepo != nil && boundRepo.Name != "" {
			repoDisplay = boundRepo.Name
		}
		if repoDisplay == "" && sc.Root != "" {
			repoDisplay = filepath.Base(sc.Root)
		}
		if repoDisplay != "" {
			if boundRepo == nil && (sc.RepoID == "" || sc.RepoID == "*") {
				repoDisplay += i18n.T("ops.unbound-suffix")
			}
			theme.SailKeyValueRow(c, i18n.T("ops.repo-label"), repoDisplay, false)
		}
		if sc.Root != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.workdir"), sc.Root, true)
		}
		if sc.MatchedRule != "" {
			theme.SailKeyValueRow(c, i18n.T("ops.matched-rule"), sc.MatchedRule, true)
		}
	})
}

func (u *Page) bindRepoFromLogScope(st *LogsPageState, sc appstate.LogsParsedScope) {
	if st.bindingRepo || u.Client == nil {
		return
	}
	st.bindingRepo = true

	name := strings.TrimSpace(sc.RepoName)
	if name == "" && sc.Root != "" {
		name = filepath.Base(sc.Root)
	}
	in := apitypes.SaveRepositoryRequest{
		Name: name,
	}
	// Check if this repo is in state.Scopes.Observed to reuse verified GitCommonDir & RemoteHint.
	if u.State != nil {
		for _, obs := range u.State.Scopes.Observed {
			if (sc.Root != "" && obs.Root == sc.Root) || (sc.GitCommonDir != "" && obs.GitCommonDir == sc.GitCommonDir) {
				if obs.GitCommonDir != "" {
					in.GitCommonDirs = []string{obs.GitCommonDir}
				}
				if obs.RemoteHint != "" {
					in.RemoteHint = obs.RemoteHint
				}
				break
			}
		}
	}
	if len(in.GitCommonDirs) == 0 && sc.GitCommonDir != "" {
		in.GitCommonDirs = []string{sc.GitCommonDir}
	}
	if in.RemoteHint == "" && sc.RemoteHint != "" {
		in.RemoteHint = sc.RemoteHint
	}
	if len(in.GitCommonDirs) == 0 && sc.Root != "" {
		in.Path = sc.Root
	}

	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		saved, err := u.Client.SaveRepository(ctx, in)
		if err != nil {
			u.UpdateUI(func() { st.bindingRepo = false })
			return err
		}
		_ = u.RefreshSync()
		u.UpdateUI(func() {
			st.bindingRepo = false
		})
		u.Notify(i18n.T("ops.repo-bound-toast", saved.Name))
		return nil
	})
}
