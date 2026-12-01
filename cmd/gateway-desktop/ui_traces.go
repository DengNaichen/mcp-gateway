package main

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"time"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/i18n"

	"github.com/egoist/mygo/ui"
)

type traceStep struct {
	ID         string         `json:"span_id"`
	Name       string         `json:"name"`
	Start      time.Time      `json:"start"`
	End        time.Time      `json:"end"`
	Error      bool           `json:"error"`
	Attributes map[string]any `json:"attributes"`
}

type traceLog struct {
	Event apitypes.Event `json:"-"`
	Trace struct {
		ID    string      `json:"trace_id"`
		Group string      `json:"group"`
		Root  traceStep   `json:"root"`
		Steps []traceStep `json:"steps"`
	} `json:"trace"`
	Scope struct {
		Agent string `json:"agent"`
		Repo  string `json:"repo_name"`
	} `json:"scope"`
	Error        string `json:"error"`
	Question     string `json:"question"`
	ToolID       string `json:"tool_id"`
	Model        string `json:"model"`
	Eligible     *int   `json:"eligible"`
	PromptTokens int    `json:"prompt_tokens"`
	OutputTokens int    `json:"output_tokens"`
	Tools        []struct {
		ID string `json:"id"`
	} `json:"tools"`
}

type traceRun struct {
	ID, Title, Agent, Repo, Status string
	Requests                       []traceLog
	Start, End, FirstSuccess       time.Time
	Discover, Schema, Invoke       int
}

type tracePageState struct {
	source   *apitypes.Bootstrap
	runs     []traceRun
	query    string
	status   int
	groupID  string
	stepID   string
	expanded map[string]bool
	scroll   ui.ScrollState
}

func readTraceLog(event apitypes.Event) (traceLog, bool) {
	var log traceLog
	if err := json.Unmarshal(event.Detail, &log); err != nil || log.Trace.Group == "" ||
		log.Trace.Root.ID == "" || log.Trace.Root.Start.IsZero() || log.Trace.Root.End.Before(log.Trace.Root.Start) {
		return traceLog{}, false
	}
	log.Event = event
	return log, true
}

func buildTraceRuns(events []apitypes.Event) []traceRun {
	groups := make(map[string][]traceLog)
	for _, event := range events {
		if log, ok := readTraceLog(event); ok {
			groups[log.Trace.Group] = append(groups[log.Trace.Group], log)
		}
	}
	runs := make([]traceRun, 0, len(groups))
	for id, group := range groups {
		slices.SortStableFunc(group, func(a, b traceLog) int { return a.Trace.Root.Start.Compare(b.Trace.Root.Start) })
		first := group[0]
		run := traceRun{ID: id, Agent: first.Scope.Agent, Repo: first.Scope.Repo, Start: first.Trace.Root.Start, Requests: group}
		for _, log := range group {
			root := log.Trace.Root
			if root.End.After(run.End) {
				run.End = root.End
			}
			switch log.Event.Kind {
			case "discover":
				run.Discover++
				if run.Title == "" {
					run.Title = strings.TrimSpace(log.Event.Title)
				}
			case "schema":
				run.Schema++
			case "invoke":
				run.Invoke++
				if log.Event.Status == "success" && (run.FirstSuccess.IsZero() || root.End.Before(run.FirstSuccess)) {
					run.FirstSuccess = root.End
				}
			}
			if log.Event.Status == "error" {
				run.Status = "error"
			}
		}
		if run.Status == "" {
			run.Status = "pending"
			if !run.FirstSuccess.IsZero() {
				run.Status = "success"
			}
		}
		if run.Title == "" {
			run.Title = first.Event.Title
		}
		if run.Title == "" {
			run.Title = first.Trace.Root.Name
		}
		runs = append(runs, run)
	}
	slices.SortFunc(runs, func(a, b traceRun) int {
		if order := b.End.Compare(a.End); order != 0 {
			return order
		}
		return strings.Compare(a.ID, b.ID)
	})
	return runs
}

func (st *tracePageState) selectRun(run traceRun) {
	st.groupID = run.ID
	st.expanded = make(map[string]bool)
	for _, log := range run.Requests {
		for _, step := range log.Trace.Steps {
			if step.Error {
				st.expanded[log.Trace.Root.ID] = true
				st.stepID = step.ID
				return
			}
		}
	}
	first := run.Requests[0].Trace.Root
	st.stepID = first.ID
	st.expanded[first.ID] = true
}

func (st *tracePageState) matches(run traceRun) bool {
	if st.status > 0 && []string{"", "success", "pending", "error"}[st.status] != run.Status {
		return false
	}
	query := strings.ToLower(strings.TrimSpace(st.query))
	if query == "" || strings.Contains(strings.ToLower(run.Title+" "+run.Agent+" "+run.Repo+" "+run.ID), query) {
		return true
	}
	return slices.ContainsFunc(run.Requests, func(log traceLog) bool {
		return strings.Contains(strings.ToLower(log.Event.Title+" "+log.Trace.ID+" "+log.Trace.Root.Name+" "+string(log.Event.Detail)), query)
	})
}

func traceDuration(d time.Duration) string {
	return fmtDurationMS(d.Milliseconds())
}

func fmtDurationMS(ms int64) string {
	if ms >= 1000 {
		return fmt.Sprintf("%.2f s", float64(ms)/1000)
	}
	if ms == 0 {
		return "<1 ms"
	}
	return fmt.Sprintf("%d ms", ms)
}

func traceStatusLabel(status string) string {
	switch status {
	case "success":
		return i18n.T("ops.trace-executed")
	case "error":
		return i18n.T("ops.status-error")
	case "needs_context":
		return i18n.T("ops.needs-context")
	case "no_match":
		return i18n.T("ops.status-miss")
	case "selected":
		return i18n.T("ops.routing-result")
	default:
		return i18n.T("ops.trace-not-executed")
	}
}

func traceStepName(name string) string {
	switch name {
	case "routing.select_services":
		return i18n.T("ops.trace-service-selection")
	case "routing.score_tools":
		return i18n.T("ops.trace-tool-scoring")
	case "routing.refine":
		return i18n.T("ops.trace-refine")
	case "upstream.call":
		return i18n.T("ops.trace-upstream")
	default:
		return name
	}
}

func (u *DesktopUI) renderCallTraces(c *ui.Context, logs *logsPageState) {
	st := &logs.trace
	if st.source != u.State {
		st.source = u.State
		st.runs = buildTraceRuns(u.State.Events)
	}
	filtered := make([]traceRun, 0, len(st.runs))
	for _, run := range st.runs {
		if st.matches(run) {
			filtered = append(filtered, run)
		}
	}
	SailCard(c.Key("trace-filters"), func() {
		ui.Row(c).FillWidth().Wrap().Gap(10).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Row(c).Wrap().Gap(10).AlignItems(ui.Center).Children(func() {
				label := i18n.T("ops.trace-search")
				SailSearchField(c.Key("trace-search"), &st.query).Placeholder(label).Label(label).Width(236)
				SailSegmented(c.Key("trace-status"), &st.status, i18n.T("ops.filter-all"), traceStatusLabel("success"),
					traceStatusLabel("pending"), traceStatusLabel("error")).Label(i18n.T("ops.event-status-filter"))
			})
			ui.Text(c, i18n.T("ops.entries-count", len(filtered))).FontSize(12).TextColor(SailInkMuted)
		})
	})
	if len(filtered) == 0 {
		if len(st.runs) == 0 {
			SailEmptyState(c, i18n.T("ops.trace-empty"), i18n.T("ops.trace-empty-detail"), "", nil)
		} else {
			SailEmptyState(c, i18n.T("ops.trace-no-match"), "", i18n.T("ops.clear-filters"), func() {
				st.query, st.status = "", 0
			})
		}
		return
	}
	active := filtered[0]
	for _, run := range filtered {
		if run.ID == st.groupID {
			active = run
			break
		}
	}
	if st.groupID != active.ID {
		st.selectRun(active)
	}
	ui.Row(c).FillWidth().Gap(22).AlignItems(ui.Start).Children(func() {
		renderTraceList(c, st, filtered, active.ID)
		u.renderTraceInspector(c, logs, active)
	})
}

func renderTraceList(c *ui.Context, st *tracePageState, runs []traceRun, activeID string) {
	applyCardElevation(ui.Column(c.Key("trace-list")).Width(376).Shrink(0).Radius(10).Background(SailBgSurface)).Clip().Children(func() {
		SailListCardHeader(c, i18n.T("ops.trace-turns"), i18n.T("ops.entries-count", len(runs)), nil)
		ui.Scroll(c.Key("trace-list-scroll")).TrackScroll(&st.scroll).FillWidth().MaxHeight(660).Children(func() {
			for _, run := range runs {
				selected := run.ID == activeID
				bg := SailBgSurface
				if selected {
					bg = SailAccentSoft
				}
				button := ui.ButtonBase(c.Key("trace-run-"+run.ID)).Column().FillWidth().Padding(12, 18).Gap(5).
					AlignItems(ui.Stretch).Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(SailDivider).Cursor(ui.CursorPointer)
				if button.Hovered() && !selected {
					button.Background(SailBgHover)
				}
				button.Children(func() {
					ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
						SailQuietStatus(c, traceStatusLabel(run.Status), traceStatusColor(run.Status), SailInkMuted)
						ui.Text(c, traceDuration(run.End.Sub(run.Start))+" · "+FormatTime(run.Start)).Font("monospace").FontSize(11).TextColor(SailInkMuted).SingleLine()
					})
					ui.Text(c, run.Title).FontSize(13).FontWeight(500).TextColor(SailInkStrong).SingleLine()
					if context := traceClientRepo(run); context != "" {
						ui.Text(c, context).FontSize(12).TextColor(SailInkMuted).SingleLine()
					}
				})
				if button.Clicked() {
					st.selectRun(run)
				}
			}
		})
	})
}

func traceStatusColor(status string) ui.Color {
	if status == "pending" {
		return SailWarningInk
	}
	return logsStatusDotColor(status)
}

func traceClientRepo(run traceRun) string {
	parts := []string{}
	if run.Agent != "" {
		parts = append(parts, run.Agent)
	}
	if run.Repo != "" {
		parts = append(parts, run.Repo)
	}
	return strings.Join(parts, " · ")
}

func (u *DesktopUI) renderTraceInspector(c *ui.Context, logs *logsPageState, run traceRun) {
	st := &logs.trace
	activeLog, activeStep := run.Requests[0], run.Requests[0].Trace.Root
	for _, log := range run.Requests {
		if log.Trace.Root.ID == st.stepID {
			activeLog, activeStep = log, log.Trace.Root
			break
		}
		if i := slices.IndexFunc(log.Trace.Steps, func(step traceStep) bool { return step.ID == st.stepID }); i >= 0 {
			activeLog, activeStep = log, log.Trace.Steps[i]
			break
		}
	}
	applyCardElevation(ui.Column(c.Key("trace-inspector")).Grow(1).MinWidth(0).Padding(20, 22).Gap(16).
		Radius(10).Background(SailBgSurface)).Children(func() {
		ui.Row(c).FillWidth().Gap(10).AlignItems(ui.Start).Justify(ui.SpaceBetween).Children(func() {
			ui.Column(c).Grow(1).MinWidth(0).Gap(5).Children(func() {
				ui.Text(c, run.Title).FontSize(15.5).FontWeight(600).TextColor(SailInkStrong).Selectable()
				if context := traceClientRepo(run); context != "" {
					ui.Text(c, context).FontSize(12).TextColor(SailInkMuted).SingleLine()
				}
			})
			if SailSmallButton(c.Key("trace-copy-id"), i18n.T("ops.trace-copy-id")).Clicked() {
				c.WriteClipboard(activeLog.Trace.ID)
				u.Notify(i18n.T("ops.trace-id-copied"))
			}
		})
		ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
			first := "—"
			if !run.FirstSuccess.IsZero() {
				first = traceDuration(run.FirstSuccess.Sub(run.Start))
			}
			logsMetricTile(c, i18n.T("ops.trace-visible-time"), traceDuration(run.End.Sub(run.Start)), "", true)
			logsMetricTile(c, i18n.T("ops.trace-first-success"), first, "", true)
			logsMetricTile(c, i18n.T("ops.trace-attempt-counts"), fmt.Sprintf("%d / %d / %d", run.Discover, run.Schema, run.Invoke), "", true)
		})
		ui.Column(c).FillWidth().Gap(4).Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, i18n.T("ops.trace-timeline")).FontSize(13).FontWeight(600).TextColor(SailInkStrong)
				ui.Text(c, i18n.T("ops.trace-visible-window")).FontSize(11).TextColor(SailInkMuted)
			})
			renderTraceRuler(c, run.End.Sub(run.Start))
			for _, log := range run.Requests {
				root := log.Trace.Root
				renderTraceStep(c, st, run, log, root, false)
				if st.expanded[root.ID] {
					for _, step := range log.Trace.Steps {
						renderTraceStep(c, st, run, log, step, true)
					}
				}
			}
		})
		u.renderTraceStepDetail(c, logs, run, activeLog, activeStep)
	})
}

const traceStepLabelWidth = 166

func renderTraceRuler(c *ui.Context, total time.Duration) {
	ui.Row(c).FillWidth().Gap(6).AlignItems(ui.Center).Children(func() {
		ui.Box(c).Width(SailControlHeightSm + traceStepLabelWidth).Shrink(0)
		ui.Row(c).Grow(1).MinWidth(0).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, "0").Font("monospace").FontSize(10).TextColor(SailInkMuted).SingleLine()
			ui.Text(c, traceDuration(total/2)).Font("monospace").FontSize(10).TextColor(SailInkMuted).SingleLine()
			ui.Text(c, traceDuration(total)).Font("monospace").FontSize(10).TextColor(SailInkMuted).SingleLine()
		})
		ui.Text(c, i18n.T("ops.duration")).Width(62).FontSize(11).TextColor(SailInkMuted).SingleLine()
	})
}

func renderTraceStep(c *ui.Context, st *tracePageState, run traceRun, log traceLog, step traceStep, child bool) {
	rootID := log.Trace.Root.ID
	ui.Row(c.Key("trace-step-row-"+step.ID)).FillWidth().AlignItems(ui.Center).
		BorderWidth(1, 0, 0, 0).BorderColor(SailDivider).Children(func() {
		if !child && len(log.Trace.Steps) != 0 {
			label := "▸"
			if st.expanded[rootID] {
				label = "▾"
			}
			disclosure := ui.ButtonBase(c.Key("trace-expand-" + rootID)).Width(SailControlHeightSm).Height(SailControlHeightSm).
				Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Radius(5).Cursor(ui.CursorPointer).Label(i18n.T("ops.trace-expand"))
			if disclosure.Hovered() {
				disclosure.Background(SailBgHover)
			}
			disclosure.Children(func() { ui.Text(c, label).FontSize(13).TextColor(SailInkMuted) })
			if disclosure.Clicked() {
				st.expanded[rootID] = !st.expanded[rootID]
				if !st.expanded[rootID] && slices.ContainsFunc(log.Trace.Steps, func(s traceStep) bool { return s.ID == st.stepID }) {
					st.stepID = rootID
				}
			}
		} else {
			ui.Box(c).Width(SailControlHeightSm).Shrink(0)
		}
		bg, bar := SailBgSurface, SailAccent
		if st.stepID == step.ID {
			bg = SailAccentSoft
		}
		if child {
			bar = SailAccentBorder
		}
		if step.Error {
			bar = SailDangerInk
		} else if !child && (log.Event.Status == "needs_context" || log.Event.Status == "no_match") {
			bar = SailWarningInk
		}
		button := ui.ButtonBase(c.Key("trace-step-" + step.ID)).Grow(1).MinWidth(0).Height(31).Gap(6).
			AlignItems(ui.Center).Background(bg).Radius(4).Cursor(ui.CursorPointer)
		if button.Hovered() && st.stepID != step.ID {
			button.Background(SailBgHover)
		}
		button.Children(func() {
			label := traceStepName(step.Name)
			if !child && (log.Event.Status == "needs_context" || log.Event.Status == "no_match" || step.Error) {
				label += " · " + traceStatusLabel(log.Event.Status)
			}
			name := ui.Text(c, label).Width(traceStepLabelWidth).Shrink(0).FontSize(12).TextColor(SailInkStrong).SingleLine().Tooltip(label)
			if child {
				name.Padding(0, 0, 0, 12)
			}
			ui.Row(c).Grow(1).MinWidth(0).Height(8).Radius(2).Clip().Background(SailBgSubtle).Children(func() {
				total := float64(max(time.Nanosecond, run.End.Sub(run.Start)))
				offset := float32(100 * float64(step.Start.Sub(run.Start)) / total)
				width := float32(100 * float64(step.End.Sub(step.Start)) / total)
				ui.Box(c).WidthPercent(offset).Shrink(0)
				ui.Box(c).WidthPercent(width).MinWidth(2).FillHeight().Radius(2).Background(bar)
			})
			ui.Text(c, traceDuration(step.End.Sub(step.Start))).Width(62).Shrink(0).Font("monospace").FontSize(11).TextColor(SailInkMuted).SingleLine()
		})
		if button.Clicked() {
			st.stepID = step.ID
		}
	})
}

func (u *DesktopUI) renderTraceStepDetail(c *ui.Context, logs *logsPageState, run traceRun, log traceLog, step traceStep) {
	SailSubtleCard(c.Key("trace-step-detail"), func() {
		ui.Row(c).FillWidth().Gap(8).Wrap().AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, traceStepName(step.Name)).FontSize(13).FontWeight(600).TextColor(SailInkStrong)
			if SailSmallButton(c.Key("trace-open-event"), i18n.T("ops.trace-open-event")).Clicked() {
				logsApplyPendingEvent(u.State.Events, logs, log.Event.ID)
			}
		})
		offset := "0 ms"
		if step.Start.After(run.Start) {
			offset = "+" + traceDuration(step.Start.Sub(run.Start))
		}
		SailKeyValueRow(c, i18n.T("ops.trace-offset"), offset, true)
		SailKeyValueRow(c, i18n.T("ops.duration"), traceDuration(step.End.Sub(step.Start)), true)
		if step.ID == log.Trace.Root.ID {
			SailKeyValueRow(c, i18n.T("ops.trace-id"), log.Trace.ID, true)
			if log.Eligible != nil {
				SailKeyValueRow(c, i18n.T("ops.candidate-narrowing"), fmt.Sprintf("%d → %d", *log.Eligible, len(log.Tools)), true)
			}
			if len(log.Tools) != 0 {
				ids := make([]string, 0, len(log.Tools))
				for _, tool := range log.Tools {
					ids = append(ids, tool.ID)
				}
				SailKeyValueRow(c, i18n.T("ops.trace-returned-tools"), strings.Join(ids, ", "), true)
			}
			if log.ToolID != "" {
				SailKeyValueRow(c, i18n.T("ops.trace-tool-id"), log.ToolID, true)
			}
			if log.Model != "" {
				SailKeyValueRow(c, i18n.T("ops.routing-model"), log.Model, true)
				SailKeyValueRow(c, i18n.T("ops.trace-input-tokens"), fmt.Sprint(log.PromptTokens), true)
				SailKeyValueRow(c, i18n.T("ops.trace-output-tokens"), fmt.Sprint(log.OutputTokens), true)
			}
		}
		if candidates, ok := step.Attributes["gateway.candidates"]; ok {
			value := fmt.Sprint(candidates)
			if selected, ok := step.Attributes["gateway.selected"]; ok {
				value += " → " + fmt.Sprint(selected)
			}
			SailKeyValueRow(c, i18n.T("ops.trace-candidates"), value, true)
		}
		for _, attr := range []struct{ key, label string }{
			{"gen_ai.request.model", "ops.routing-model"},
			{"gen_ai.tool.name", "ops.meta-tool"},
			{"gateway.service", "ops.trace-service"},
			{"gateway.protocol", "ops.protocol-method"},
			{"gen_ai.usage.input_tokens", "ops.trace-input-tokens"},
			{"gen_ai.usage.output_tokens", "ops.trace-output-tokens"},
		} {
			if value, ok := step.Attributes[attr.key]; ok {
				label := attr.label
				if attr.key == "gen_ai.tool.name" && step.ID != log.Trace.Root.ID {
					label = "ops.trace-tool-id"
				}
				SailKeyValueRow(c, i18n.T(label), fmt.Sprint(value), true)
			}
		}
		if log.Error != "" && (step.ID == log.Trace.Root.ID || step.Error) {
			SailAlertBox(c, ToneDanger, i18n.T("ops.execution-error"), log.Error)
		} else if log.Question != "" && step.ID == log.Trace.Root.ID {
			SailAlertBox(c, ToneWarning, i18n.T("ops.needs-context"), log.Question)
		}
	})
}
