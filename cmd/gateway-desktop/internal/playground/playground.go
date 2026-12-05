package playground

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type Page struct {
	*appstate.Core
	local *PlaygroundState
}

type playgroundDemoExample struct {
	Short  string
	Intent string
}

// playgroundDemoExamples is resolved on every render so the sample intents
// follow the active UI language instead of being frozen at package init.
func playgroundDemoExamples() []playgroundDemoExample {
	return []playgroundDemoExample{
		{Short: i18n.T("ops.sample-short-errors"), Intent: i18n.T("ops.sample-intent-errors")},
		{Short: i18n.T("ops.sample-short-ownership"), Intent: i18n.T("ops.sample-intent-ownership")},
		{Short: i18n.T("ops.sample-short-deploys"), Intent: i18n.T("ops.sample-intent-deploys")},
	}
}

type PlaygroundState struct {
	Intent            string
	context           string
	showContext       bool
	serviceScopeLabel string
	selectedServiceID string
	simRepoLabel      string
	SimRepoKey        string // "": 管理员全量, "*": 未绑定新仓库, or repo.ID
	includeDemo       bool

	routing    bool
	routeError string
	result     *apitypes.DiscoverResult

	selectedTool *apitypes.Selection
	inspectorTab int // 0: Input Schema, 1: 发起试调用
	argsText     string
	fieldsText   string
	invoking     bool
	invokeError  string
	invocation   *apitypes.InvokeResult

	policy *pgPolicyState
}

func (u *Page) PlaygroundState() *PlaygroundState {
	if u.local == nil {
		u.local = &PlaygroundState{
			serviceScopeLabel: i18n.T("ops.all-enabled-services"),
			simRepoLabel:      i18n.T("ops.admin-all"),
			argsText:          "{}",
		}
	}
	return u.local
}

func (st *PlaygroundState) clearSelection() {
	st.result = nil
	st.selectedTool = nil
	st.invocation = nil
}

type playgroundViewModel struct {
	serversByID    map[string]apitypes.Server
	scopeOptions   []string
	scopeLabelToID map[string]string
	repoOptions    []string
	repoLabelToKey map[string]string
	eligibleCount  int
}

func pgBuildScopeOptions(servers []apitypes.Server, st *PlaygroundState) (
	serversByID map[string]apitypes.Server,
	scopeOptions []string,
	scopeLabelToID map[string]string,
) {
	serversByID = make(map[string]apitypes.Server, len(servers))
	allLabel := i18n.T("ops.all-enabled-services")
	scopeOptions = []string{allLabel}
	scopeLabelToID = map[string]string{allLabel: ""}
	for _, srv := range servers {
		serversByID[srv.ID] = srv
		if !srv.Enabled || (srv.Demo && !st.includeDemo) {
			continue
		}
		label := fmt.Sprintf("%s (%s)", srv.Name, srv.ID)
		if srv.Demo {
			label += i18n.T("ops.demo-suffix")
		}
		scopeOptions = append(scopeOptions, label)
		scopeLabelToID[label] = srv.ID
	}
	if _, ok := scopeLabelToID[st.serviceScopeLabel]; !ok {
		st.serviceScopeLabel = scopeOptions[0]
		st.selectedServiceID = ""
	} else {
		st.selectedServiceID = scopeLabelToID[st.serviceScopeLabel]
	}
	return serversByID, scopeOptions, scopeLabelToID
}

func pgBuildRepoOptions(repos []apitypes.Repository, st *PlaygroundState) (repoOptions []string, repoLabelToKey map[string]string) {
	adminAll := i18n.T("ops.admin-all")
	unboundRepo := i18n.T("ops.unbound-new-repo")
	repoOptions = []string{adminAll, unboundRepo}
	repoLabelToKey = map[string]string{
		adminAll:    "",
		unboundRepo: "*",
	}
	repoKeyToLabel := map[string]string{
		"":  i18n.T("ops.admin-all"),
		"*": i18n.T("ops.unbound-new-repo"),
	}
	for _, repo := range repos {
		lbl := repo.Name
		if lbl == "" {
			lbl = repo.ID
		} else if _, dup := repoLabelToKey[lbl]; dup {
			lbl = fmt.Sprintf("%s (%s)", repo.Name, repo.ID)
		}
		repoOptions = append(repoOptions, lbl)
		repoLabelToKey[lbl] = repo.ID
		repoKeyToLabel[repo.ID] = lbl
	}
	if lbl, ok := repoKeyToLabel[st.SimRepoKey]; ok {
		st.simRepoLabel = lbl
	} else {
		st.SimRepoKey = ""
		st.simRepoLabel = i18n.T("ops.admin-all")
	}
	return repoOptions, repoLabelToKey
}

func pgCountEligibleTools(
	state *apitypes.Bootstrap,
	st *PlaygroundState,
	serversByID map[string]apitypes.Server,
) int {
	var simGrants []apitypes.ServiceGrant
	if st.SimRepoKey != "" {
		simGrants, _, _ = appstate.ResolveEffectiveScopeRule(state.Scopes, st.SimRepoKey)
	}

	eligibleCount := 0
	for _, t := range state.Registry.Tools {
		if !t.Enabled {
			continue
		}
		srv, ok := serversByID[t.ServerID]
		if !ok || !srv.Enabled || (srv.Demo && !st.includeDemo) {
			continue
		}
		if st.selectedServiceID != "" && t.ServerID != st.selectedServiceID {
			continue
		}
		if st.SimRepoKey != "" && !appstate.ScopeGrantAllowsTool(simGrants, t) {
			continue
		}
		eligibleCount++
	}
	return eligibleCount
}

func buildPlaygroundViewModel(state *apitypes.Bootstrap, st *PlaygroundState) playgroundViewModel {
	serversByID, scopeOptions, scopeLabelToID := pgBuildScopeOptions(state.Registry.Servers, st)
	repoOptions, repoLabelToKey := pgBuildRepoOptions(state.Scopes.Repositories, st)

	return playgroundViewModel{
		serversByID:    serversByID,
		scopeOptions:   scopeOptions,
		scopeLabelToID: scopeLabelToID,
		repoOptions:    repoOptions,
		repoLabelToKey: repoLabelToKey,
		eligibleCount:  pgCountEligibleTools(state, st, serversByID),
	}
}

func (u *Page) RenderPlayground(c *ui.Context) {
	state := u.State
	st := u.PlaygroundState()

	if replay, ok := u.ConsumePendingReplay(); ok {
		pgApplyReplayHandoff(st, state, replay)
	}

	vm := buildPlaygroundViewModel(state, st)

	theme.SailSectionHeader(c, i18n.T("ops.playground"), "", func() {
		ui.Text(c, i18n.T("ops.candidates", vm.eligibleCount)).
			FontSize(12.5).
			FontFeatures("tnum").
			TextColor(theme.SailInkMuted).
			SingleLine()
	})

	ui.Row(c).FillWidth().Gap(24).AlignItems(ui.Start).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(24).Children(func() {
			u.renderPlaygroundComposer(c, st, state, vm)
			u.renderPlaygroundResults(c, st, vm)
			u.renderPlaygroundPolicyPanel(c, st, state, vm)
		})
		ui.Column(c).Grow(1).MinWidth(0).Gap(24).Children(func() {
			u.renderPlaygroundInspector(c, st)
		})
	})
}

func pgApplyReplayHandoff(st *PlaygroundState, _ *apitypes.Bootstrap, replay appstate.PlaygroundReplayIntent) {
	if replay.Intent != "" {
		st.Intent = replay.Intent
	}
	applyPlaygroundReplayScope(st, replay)
	st.includeDemo = false
	st.selectedServiceID = ""
	st.serviceScopeLabel = i18n.T("ops.all-enabled-services")
	st.clearSelection()
	st.routeError = ""
	st.invokeError = ""
}

func applyPlaygroundReplayScope(st *PlaygroundState, replay appstate.PlaygroundReplayIntent) {
	if replay.HasScope {
		st.SimRepoKey = replay.RepoKey
	} else {
		st.SimRepoKey = ""
	}
}

func ActivePlaygroundSimScope(st *PlaygroundState) *apitypes.SimScope {
	return &apitypes.SimScope{
		RepoKey: st.SimRepoKey,
	}
}

func (u *Page) renderPlaygroundComposer(
	c *ui.Context,
	st *PlaygroundState,
	state *apitypes.Bootstrap,
	vm playgroundViewModel,
) {
	theme.SailCard(c, func() {
		theme.SailCardTitle(c, i18n.T("ops.task-intent"), "", func() {
			ui.Text(c, "⌘+Enter").FontSize(11.5).Font("monospace").TextColor(theme.SailInkFaint).SingleLine()
		})

		ui.TextArea(c.Key("pg-intent"), &st.Intent).
			Placeholder(i18n.T("ops.task-intent-placeholder")).
			Lines(3, 6).
			FillWidth().
			OnTextKey(func(k ui.TextKey) bool {
				if k.Key == ui.KeyEnter && (k.Mods == ui.Cmd || k.Mods == ui.Ctrl) {
					intent := k.Text()
					st.Intent = intent
					u.runPlaygroundDiscover(st, intent)
					return true
				}
				return false
			})

		if st.showContext {
			ui.Column(c).FillWidth().Gap(5).Children(func() {
				ui.Text(c, i18n.T("ops.extra-context")).FontSize(12).FontWeight(600).TextColor(theme.SailInkMuted)
				ui.TextArea(c.Key("pg-context"), &st.context).
					Placeholder(i18n.T("ops.extra-context-placeholder")).
					Lines(2, 4).
					FillWidth()
			})
		}

		pgRenderComposerDemoRow(c, st)
		ui.Box(c).FillWidth().Height(1).Background(theme.SailDivider)
		pgRenderComposerScopeSelectors(c, st, state, vm)
		u.pgRenderComposerFooter(c, st)
	})
}

func pgRenderComposerDemoRow(c *ui.Context, st *PlaygroundState) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(8).Wrap().Children(func() {
		ctxLabel := i18n.T("ops.context-open")
		if st.showContext {
			ctxLabel = i18n.T("ops.context-close")
		}
		if theme.SailSmallButton(c.Key("pg-toggle-context"), ctxLabel).Clicked() {
			st.showContext = !st.showContext
		}

		ui.Row(c).Gap(6).AlignItems(ui.Center).Wrap().Children(func() {
			for i, ex := range playgroundDemoExamples() {
				if theme.SailSmallButton(c.Key(fmt.Sprintf("pg-demo-%d", i)), ex.Short).Clicked() {
					st.Intent = ex.Intent
					st.includeDemo = true
					st.selectedServiceID = ""
					st.serviceScopeLabel = i18n.T("ops.all-enabled-services")
					st.SimRepoKey = ""
					st.simRepoLabel = i18n.T("ops.admin-all")
					st.clearSelection()
					st.routeError = ""
					st.invokeError = ""
				}
			}
		})
	})
}

func pgRenderComposerScopeSelectors(c *ui.Context, st *PlaygroundState, state *apitypes.Bootstrap, vm playgroundViewModel) {
	ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("ops.services")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			if ui.Select(c.Key("pg-scope"), &st.serviceScopeLabel, vm.scopeOptions).MinWidth(164).Changed() {
				st.selectedServiceID = vm.scopeLabelToID[st.serviceScopeLabel]
				st.clearSelection()
			}
		})

		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, i18n.T("ops.repo-label")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			if ui.Select(c.Key("pg-sim-repo"), &st.simRepoLabel, vm.repoOptions).MinWidth(156).Changed() {
				st.SimRepoKey = vm.repoLabelToKey[st.simRepoLabel]
				st.clearSelection()
			}
		})
	})
}

func (u *Page) pgRenderComposerFooter(c *ui.Context, st *PlaygroundState) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Wrap().Children(func() {
		if ui.Checkbox(c.Key("pg-include-demo"), &st.includeDemo, i18n.T("ops.demo-tools")).Changed() {
			st.clearSelection()
		}

		btnLabel := i18n.T("ops.start-routing")
		if st.routing {
			btnLabel = i18n.T("ops.routing-in-progress")
		}
		if theme.SailPrimaryButton(c.Key("pg-discover-btn"), btnLabel).
			Disabled(strings.TrimSpace(st.Intent) == "" || st.routing).
			Clicked() {
			u.runPlaygroundDiscover(st, st.Intent)
		}
	})
}

func (u *Page) renderPlaygroundResults(c *ui.Context, st *PlaygroundState, vm playgroundViewModel) {
	theme.SailFlushCard(c, func() {
		pgRenderResultsHeader(c, st.result)

		if st.routeError != "" {
			ui.Column(c).FillWidth().Padding(16, 20).Children(func() {
				theme.SailAlertBox(c, theme.ToneDanger, i18n.T("ops.routing-failed"), st.routeError)
			})
		}
		if st.routing {
			ui.Column(c).FillWidth().Padding(32, 20).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Label(i18n.T("ops.discovering-tools"))
				ui.Text(c, i18n.T("ops.evaluating-candidates")).FontSize(13).TextColor(theme.SailInkMuted)
			})
			return
		}

		res := st.result
		if res == nil {
			if st.routeError == "" {
				ui.Column(c).FillWidth().Padding(20).Children(func() {
					theme.SailEmptyState(c, i18n.T("ops.no-routing-yet"), "", "", nil)
				})
			}
			return
		}

		if res.Summary != "" || res.Question != "" {
			pgRenderResultsSummaryBanner(c, res)
		}
		if len(res.Tools) == 0 {
			ui.Column(c).FillWidth().Padding(20).Children(func() {
				theme.SailEmptyState(c, i18n.T("ops.no-tool-matched"), "", "", nil)
			})
			return
		}

		for idx, sel := range res.Tools {
			srvName := sel.ServerID
			if srv, ok := vm.serversByID[sel.ServerID]; ok && srv.Name != "" {
				srvName = srv.Name
			}
			u.pgRenderResultRow(c, st, pgResultRowProps{
				idx:        idx,
				sel:        sel,
				srvName:    srvName,
				isSelected: st.selectedTool != nil && st.selectedTool.ID == sel.ID,
				isLast:     idx == len(res.Tools)-1,
			})
		}
	})
}

func pgRenderResultsHeader(c *ui.Context, res *apitypes.DiscoverResult) {
	var headerNote string
	if res != nil {
		headerNote = i18n.T("ops.candidates-with-latency", res.Eligible, res.DurationMS)
		if res.PromptTokens+res.OutputTokens > 0 {
			headerNote += fmt.Sprintf(" · %d tok", res.PromptTokens+res.OutputTokens)
		}
	}
	theme.SailListCardHeader(c, i18n.T("ops.routing-result"), headerNote, func() {
		if res == nil {
			return
		}
		switch res.Status {
		case "selected":
			theme.SailQuietStatus(c, i18n.T("ops.routing-matched"), theme.SailSuccessInk, theme.SailInkStrong)
		case "needs_context":
			theme.SailBadge(c, i18n.T("ops.routing-needs-more"), theme.ToneWarning)
		case "error", "failed":
			theme.SailBadge(c, discoveryStatusLabel(res.Status), theme.ToneDanger)
		default:
			theme.SailQuietStatus(c, discoveryStatusLabel(res.Status), theme.SailInkFaint, theme.SailInkMuted)
		}
	})
}

func pgRenderResultsSummaryBanner(c *ui.Context, res *apitypes.DiscoverResult) {
	ui.Column(c).
		FillWidth().
		Padding(14, 20).
		Gap(4).
		Background(theme.SailBgSubtle).
		BorderWidth(0, 0, 1, 0).
		BorderColor(theme.SailDivider).
		Children(func() {
			if res.Summary != "" {
				ui.Text(c, res.Summary).FontSize(13).LineHeight(1.48).FontWeight(500).TextColor(theme.SailInkStrong)
			}
			if res.Question != "" {
				ui.Text(c, i18n.T("ops.suggested-followup", res.Question)).FontSize(12.5).TextColor(theme.SailWarningInk)
			}
		})
}

type pgResultRowProps struct {
	idx        int
	sel        apitypes.Selection
	srvName    string
	isSelected bool
	isLast     bool
}

func (u *Page) pgRenderResultRow(c *ui.Context, st *PlaygroundState, p pgResultRowProps) {
	sel := p.sel
	rowBtn := ui.ButtonBase(c.Key("pg-hit-"+sel.ID)).
		FillWidth().
		Padding(13, 20).
		Gap(14).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Cursor(ui.CursorPointer)
	if !p.isLast {
		rowBtn.BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider)
	}
	if p.isSelected {
		rowBtn.Background(theme.SailAccentSoft)
	} else if rowBtn.Hovered() {
		rowBtn.Background(theme.SailBgHover)
	}

	rowBtn.Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(4).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Textf(c, "#%d", p.idx+1).Font("monospace").FontSize(11.5).FontWeight(600).TextColor(theme.SailInkFaint).SingleLine()
				nameCol := theme.SailInkStrong
				if p.isSelected {
					nameCol = theme.SailAccent
				}
				ui.Text(c, sel.Name).Font("monospace").FontSize(13).FontWeight(600).TextColor(nameCol).SingleLine()
				ui.Text(c, p.srvName).FontSize(11.5).TextColor(theme.SailInkFaint).SingleLine()
			})

			if sel.Reason != "" {
				ui.Text(c, sel.Reason).FontSize(12.5).LineHeight(1.42).TextColor(theme.SailInkMuted).MaxLines(2)
			} else {
				theme.SailDescSummary(c, sel.Description, "", 1)
			}
		})

		if !sel.ReadOnly {
			theme.SailBadge(c, i18n.T("ops.write-access"), theme.ToneWarning).Shrink(0)
		}
	})

	if rowBtn.Clicked() {
		st.selectTool(sel)
	}
}

func (u *Page) renderPlaygroundInspector(c *ui.Context, st *PlaygroundState) {
	theme.SailCard(c, func() {
		theme.SailCardTitle(c, i18n.T("ops.tool-inspector"), "", func() {
			if st.selectedTool != nil {
				if st.selectedTool.ReadOnly {
					ui.Text(c, i18n.T("ops.read-only")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
				} else {
					theme.SailBadge(c, i18n.T("ops.write-access"), theme.ToneWarning)
				}
			}
		})

		sel := st.selectedTool
		if sel == nil {
			theme.SailEmptyState(c, i18n.T("ops.no-tool-selected"), "", "", nil)
			return
		}

		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Text(c, sel.ID).Font("monospace").FontSize(14).Bold().TextColor(theme.SailInkStrong).Selectable()
			if sel.Reason != "" {
				ui.Text(c, sel.Reason).FontSize(12.5).LineHeight(1.45).TextColor(theme.SailAccent)
			}
			if strings.TrimSpace(sel.Description) != "" {
				theme.SailDescriptionDetail(c, "pg-desc-"+sel.ID, sel.Description)
			}
		})

		ui.Segmented(c.Key("pg-inspector-tab"), &st.inspectorTab, "Input Schema", i18n.T("ops.start-trial-call")).Label(i18n.T("ops.inspector-mode"))

		if st.inspectorTab == 0 {
			theme.SailCodeBlock(c, "INPUT SCHEMA", telemetry.PrettyJSON(sel.InputSchema), func() {
				u.Notify(i18n.T("ops.copied-schema"))
			})

			if theme.SailPrimaryButton(c.Key("pg-goto-invoke"), i18n.T("ops.try-this-tool")).Clicked() {
				st.inspectorTab = 1
			}
			return
		}

		// Tab 1: Direct Invoke Workbench.
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, i18n.T("ops.arguments-json")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
				if theme.SailSmallButton(c.Key("pg-reset-args"), i18n.T("ops.example-args")).Clicked() {
					st.argsText = initialArgsForTool(sel.Tool)
					st.invokeError = ""
				}
			})
			ui.TextArea(c.Key("pg-args-"+sel.ID), &st.argsText).
				Font("monospace").
				Lines(6, 12).
				FillWidth()
		})

		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Text(c, i18n.T("ops.field-trimming")).FontSize(12.5).FontWeight(600).TextColor(theme.SailInkBody)
			ui.TextInput(c.Key("pg-fields"), &st.fieldsText).
				Font("monospace").
				Placeholder(i18n.T("ops.field-trimming-placeholder")).
				FillWidth()
		})

		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			invokeLabel := i18n.T("ops.invoke")
			if st.invoking {
				invokeLabel = i18n.T("ops.invoking")
			}
			if theme.SailPrimaryButton(c.Key("pg-invoke-btn"), invokeLabel).Disabled(st.invoking).Clicked() {
				u.runPlaygroundInvoke(st, sel.ID)
			}
		})

		if st.invokeError != "" {
			theme.SailAlertBox(c, theme.ToneDanger, i18n.T("ops.invoke-failed"), st.invokeError)
		}

		if inv := st.invocation; inv != nil {
			title := fmt.Sprintf("RESPONSE · %s · %d ms", inv.Protocol, inv.DurationMS)
			theme.SailCodeBlock(c, title, telemetry.PrettyJSON(inv.Data), func() {
				u.Notify(i18n.T("ops.copied-invoke-result"))
			})
		}
	})
}

func (st *PlaygroundState) selectTool(sel apitypes.Selection) {
	st.selectedTool = &sel
	st.inspectorTab = 0
	st.argsText = initialArgsForTool(sel.Tool)
	st.fieldsText = ""
	st.invokeError = ""
	st.invocation = nil
}

func initialArgsForTool(t apitypes.Tool) string {
	if len(t.Example) > 0 {
		return telemetry.PrettyJSON(t.Example)
	}
	if len(t.InputSchema) > 0 {
		return telemetry.PrettyJSON(exampleFromSchema(t.InputSchema))
	}
	return "{}"
}

func (u *Page) runPlaygroundDiscover(st *PlaygroundState, intent string) {
	trimmed := strings.TrimSpace(intent)
	if trimmed == "" || st.routing || u.Client == nil {
		return
	}

	req := apitypes.DiscoverRequest{
		Intent:      intent,
		Context:     st.context,
		IncludeDemo: st.includeDemo,
	}
	if st.selectedServiceID != "" {
		req.Services = []string{st.selectedServiceID}
	}
	simScope := ActivePlaygroundSimScope(st)

	timeoutSec := 45
	if u.State != nil && u.State.Settings.TimeoutSeconds > 0 {
		timeoutSec = u.State.Settings.TimeoutSeconds
	}

	st.routing = true
	st.routeError = ""
	st.result = nil
	st.selectedTool = nil
	st.invocation = nil
	st.invokeError = ""

	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeoutSec+15)*time.Second)
		defer cancel()

		res, err := u.Client.DiscoverScoped(ctx, req, simScope)
		if err != nil {
			if apiclient.IsUnauthorized(err) {
				u.UpdateUI(func() { st.routing = false })
				return err
			}
			_ = u.RefreshSync()
			u.UpdateUI(func() {
				st.routing = false
				st.routeError = err.Error()
			})
			return nil
		}

		u.UpdateUI(func() {
			st.routing = false
			st.result = &res
			if len(res.Tools) > 0 {
				st.selectTool(res.Tools[0])
			}
		})
		_ = u.RefreshSync()
		return nil
	})
}

func (u *Page) runPlaygroundInvoke(st *PlaygroundState, toolID string) {
	if st.invoking || u.Client == nil {
		return
	}

	rawArgs := strings.TrimSpace(st.argsText)
	if rawArgs == "" {
		rawArgs = "{}"
	}
	var parsedArgs map[string]any
	if err := json.Unmarshal([]byte(rawArgs), &parsedArgs); err != nil {
		st.invokeError = i18n.T("ops.invalid-json-arguments", err.Error())
		return
	}
	if parsedArgs == nil {
		parsedArgs = map[string]any{}
	}

	var fields []string
	for _, part := range strings.Split(st.fieldsText, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			fields = append(fields, trimmed)
		}
	}

	req := apitypes.InvokeRequest{
		ToolID:    toolID,
		Arguments: parsedArgs,
		Fields:    fields,
	}

	st.invoking = true
	st.invokeError = ""
	st.invocation = nil

	u.RunAsync(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
		defer cancel()

		res, err := u.Client.Invoke(ctx, req)
		if err != nil {
			if apiclient.IsUnauthorized(err) {
				u.UpdateUI(func() { st.invoking = false })
				return err
			}
			_ = u.RefreshSync()
			u.UpdateUI(func() {
				st.invoking = false
				st.invokeError = err.Error()
			})
			return nil
		}

		u.UpdateUI(func() {
			st.invoking = false
			st.invocation = &res
		})
		_ = u.RefreshSync()
		return nil
	})
}

func discoveryStatusLabel(status string) string {
	switch status {
	case "selected":
		return i18n.T("ops.routing-matched")
	case "needs_context":
		return i18n.T("ops.routing-needs-more")
	case "no_match":
		return i18n.T("ops.no-match")
	default:
		return status
	}
}
