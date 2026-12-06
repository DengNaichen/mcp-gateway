package traces

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	appstate "github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/app"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

const traceQueryPageSize = 200

type traceRemotePage struct {
	loading    bool
	loaded     bool
	err        string
	items      []apitypes.Event
	nextCursor string
	hasMore    bool
}

type TracePageState struct {
	source    *apitypes.Bootstrap
	tasks     []TraceTask
	ungrouped int
	remote    traceRemotePage
	query     string
	clientIdx int
	TaskID    string
	SpanID    string
	scroll    ui.ScrollState
}

func mergeTraceEvents(local, remote []apitypes.Event) []apitypes.Event {
	if len(remote) == 0 {
		return local
	}
	if len(local) == 0 {
		return remote
	}
	seen := make(map[string]struct{}, len(local)+len(remote))
	out := make([]apitypes.Event, 0, len(local)+len(remote))
	for _, ev := range local {
		if ev.ID != "" {
			if _, dup := seen[ev.ID]; dup {
				continue
			}
			seen[ev.ID] = struct{}{}
		}
		out = append(out, ev)
	}
	for _, ev := range remote {
		if ev.ID != "" {
			if _, dup := seen[ev.ID]; dup {
				continue
			}
			seen[ev.ID] = struct{}{}
		}
		out = append(out, ev)
	}
	return out
}

func (st *TracePageState) rebuildTasks(state *apitypes.Bootstrap) {
	var local []apitypes.Event
	if state != nil {
		local = state.Events
	}
	st.tasks, st.ungrouped = BuildTraceTasks(mergeTraceEvents(local, st.remote.items))
}

func (u *Page) TracesState() *TracePageState {
	if u.local == nil {
		u.local = &TracePageState{}
	}
	st := u.local
	if st.source != u.State {
		st.source = u.State
		st.rebuildTasks(u.State)
	}
	return st
}

func (u *Page) fetchTracePage(st *TracePageState, appendPage bool) {
	if u.Client == nil || st.remote.loading {
		return
	}
	filter := apitypes.EventFilter{
		HasTrace: true,
		Limit:    traceQueryPageSize,
	}
	if appendPage {
		if !st.remote.hasMore || st.remote.nextCursor == "" {
			return
		}
		filter.Before = st.remote.nextCursor
	}
	st.remote.loading = true
	st.remote.err = ""
	client := u.Client
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		page, err := client.QueryEvents(ctx, filter)
		u.UpdateUI(func() {
			st.remote.loading = false
			if err != nil {
				st.remote.err = err.Error()
				return
			}
			st.remote.loaded = true
			st.remote.err = ""
			if appendPage {
				st.remote.items = append(st.remote.items, page.Items...)
			} else {
				st.remote.items = page.Items
			}
			st.remote.nextCursor = page.NextCursor
			st.remote.hasMore = page.HasMore && page.NextCursor != ""
			st.rebuildTasks(u.State)
		})
	}()
}

func taskForRequest(tasks []TraceTask, group, spanID string) int {
	return slices.IndexFunc(tasks, func(task TraceTask) bool {
		return task.Turn == group && slices.ContainsFunc(task.Requests, func(req traceRequest) bool {
			return req.Trace.Root.ID == spanID
		})
	})
}

func (u *Page) HasTrace(group, spanID string) bool {
	return taskForRequest(u.TracesState().tasks, group, spanID) >= 0
}

// OpenTrace shows the task containing a request and selects its step.
func (u *Page) OpenTrace(group, spanID string) {
	st := u.TracesState()
	i := taskForRequest(st.tasks, group, spanID)
	if i < 0 {
		return
	}
	st.query, st.clientIdx = "", 0
	st.TaskID, st.SpanID = st.tasks[i].ID, spanID
	u.Navigate(appstate.ViewTraces)
}

func (st *TracePageState) selectTask(task TraceTask) {
	st.TaskID = task.ID
	st.SpanID = task.Requests[0].Trace.Root.ID
	for _, req := range task.Requests {
		if appstate.LogsIsErrorStatus(req.Event.Status) || appstate.LogsIsUnmatchedStatus(req.Event.Status) {
			st.SpanID = req.Trace.Root.ID
			return
		}
	}
}

func (st *TracePageState) matches(task TraceTask, client string) bool {
	if client != "" && task.Agent != client {
		return false
	}
	query := strings.ToLower(strings.TrimSpace(st.query))
	if query == "" || strings.Contains(strings.ToLower(task.Title+" "+traceClientName(task.Agent)+" "+task.Repo), query) {
		return true
	}
	return slices.ContainsFunc(task.Requests, func(req traceRequest) bool {
		return strings.Contains(strings.ToLower(req.Event.Title), query)
	})
}

func traceClients(tasks []TraceTask) []string {
	var clients []string
	for _, task := range tasks {
		if task.Agent != "" && !slices.Contains(clients, task.Agent) {
			clients = append(clients, task.Agent)
		}
	}
	slices.Sort(clients)
	return clients
}

func (u *Page) RenderTraces(c *ui.Context) {
	if u.State == nil {
		return
	}
	st := u.TracesState()
	if !st.remote.loaded && !st.remote.loading && st.remote.err == "" && u.Client != nil {
		u.fetchTracePage(st, false)
	}
	clients := traceClients(st.tasks)
	labels := []string{i18n.T("ops.filter-all")}
	for _, id := range clients {
		labels = append(labels, traceClientName(id))
	}
	if st.clientIdx >= len(labels) {
		st.clientIdx = 0
	}
	client := ""
	if st.clientIdx > 0 {
		client = clients[st.clientIdx-1]
	}
	filtered := make([]TraceTask, 0, len(st.tasks))
	for _, task := range st.tasks {
		if st.matches(task, client) {
			filtered = append(filtered, task)
		}
	}

	theme.SailSectionHeader(c, i18n.T("nav.traces"), "", func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			if st.remote.loading {
				ui.Spinner(c).Label(i18n.T("ops.loading"))
			}
			label := i18n.T("ops.trace-search")
			theme.SailSearchField(c.Key("trace-search"), &st.query).Placeholder(label).Label(label).Width(236)
			if len(labels) > 2 {
				theme.SailSegmented(c.Key("trace-client"), &st.clientIdx, labels...).Label(i18n.T("ops.trace-client-filter"))
			}
		})
	})

	if len(st.tasks) == 0 {
		action, open := "", func() {}
		if st.ungrouped > 0 {
			action, open = i18n.T("ops.trace-ungrouped-open"), func() { u.Navigate(appstate.ViewLogs) }
		}
		theme.SailEmptyState(c, i18n.T("ops.trace-empty"), i18n.T("ops.trace-empty-detail"), action, open)
		return
	}
	if len(filtered) == 0 {
		theme.SailEmptyState(c, i18n.T("ops.trace-no-match"), "", i18n.T("ops.clear-filters"), func() {
			st.query, st.clientIdx = "", 0
		})
		return
	}
	group, _, _ := strings.Cut(st.TaskID, "/")
	i := taskForRequest(filtered, group, st.SpanID)
	if i >= 0 {
		st.TaskID = filtered[i].ID
	} else {
		i = max(0, slices.IndexFunc(filtered, func(task TraceTask) bool { return task.ID == st.TaskID }))
		st.selectTask(filtered[i])
	}
	active := filtered[i]
	ui.Row(c).FillWidth().Gap(22).AlignItems(ui.Start).Children(func() {
		u.renderTraceList(c, st, filtered, active.ID)
		u.renderTraceDetail(c, st, active)
	})
}

func (u *Page) renderTraceList(c *ui.Context, st *TracePageState, tasks []TraceTask, activeID string) {
	theme.ApplyCardElevation(ui.Column(c.Key("trace-list")).Width(376).Shrink(0).Radius(10).Background(theme.SailBgSurface)).Clip().Children(func() {
		theme.SailListCardHeader(c, i18n.T("ops.trace-tasks"), fmt.Sprint(len(tasks)), nil)
		ui.Scroll(c.Key("trace-list-scroll")).TrackScroll(&st.scroll).FillWidth().MaxHeight(660).Children(func() {
			for _, task := range tasks {
				renderTraceTaskRow(c, st, task, task.ID == activeID)
			}
			if st.remote.hasMore {
				ui.Row(c).FillWidth().Padding(10, 16).Justify(ui.Center).Children(func() {
					if theme.SailSmallButton(c.Key("trace-load-older"), i18n.T("policy.load-older")).Disabled(st.remote.loading).Clicked() {
						u.fetchTracePage(st, true)
					}
				})
			}
			if st.ungrouped > 0 {
				ui.Column(c).FillWidth().Padding(12, 18).Gap(6).BorderWidth(1, 0, 0, 0).BorderColor(theme.SailDivider).Children(func() {
					ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
						ui.Text(c, i18n.T("ops.trace-ungrouped")).FontSize(11.5).FontWeight(600).TextColor(theme.SailInkFaint)
						ui.Textf(c, "%d", st.ungrouped).FontSize(11.5).TextColor(theme.SailInkFaint).FontFeatures("tnum")
					})
					ui.Text(c, i18n.T("ops.trace-ungrouped-detail")).FontSize(12).TextColor(theme.SailInkMuted)
					if theme.SailSmallButton(c.Key("trace-ungrouped-open"), i18n.T("ops.trace-ungrouped-open")).Clicked() {
						u.Navigate(appstate.ViewLogs)
					}
				})
			}
		})
	})
}

func renderTraceTaskRow(c *ui.Context, st *TracePageState, task TraceTask, selected bool) {
	bg := theme.SailBgSurface
	if selected {
		bg = theme.SailAccentSoft
	}
	button := ui.ButtonBase(c.Key("trace-task-"+task.ID)).Column().FillWidth().Padding(11, 16).Gap(4).
		AlignItems(ui.Stretch).Background(bg).BorderWidth(0, 0, 1, 0).BorderColor(theme.SailDivider).Cursor(ui.CursorPointer)
	if button.Hovered() && !selected {
		button.Background(theme.SailBgHover)
	}
	dot, tone := traceStateTone(task.State)
	button.Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Children(func() {
			theme.SailStatusDot(c, dot)
			ui.Text(c, task.Title).Grow(1).MinWidth(0).FontSize(13).FontWeight(550).TextColor(theme.SailInkStrong).SingleLine().Tooltip(task.Title)
			ui.Text(c, telemetry.FormatTime(task.Start)).Shrink(0).FontSize(11.5).TextColor(theme.SailInkFaint).FontFeatures("tnum").SingleLine()
		})
		ui.Row(c).FillWidth().Gap(6).Wrap().AlignItems(ui.Center).Padding(0, 0, 0, 14).Children(func() {
			if icon, ok := theme.ClientIcon(task.Agent); ok {
				ui.Image(c, icon).Size(14, 14).Shrink(0).TextColor(theme.SailInkStrong)
			}
			parts := []string{}
			if name := traceClientName(task.Agent); name != "" {
				parts = append(parts, name)
			}
			if task.Of > 1 {
				parts = append(parts, i18n.T("ops.trace-task-position", task.Index, task.Of))
			}
			parts = append(parts, i18n.T("ops.trace-steps-count", len(task.Requests)), traceDuration(task.End.Sub(task.Start)))
			ui.Text(c, strings.Join(parts, " · ")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			if task.Errors > 0 && task.State == taskDone {
				ui.Text(c, i18n.T("ops.trace-errors-count", task.Errors)).FontSize(12).TextColor(theme.SailDangerInk).SingleLine()
			}
			if task.State != taskDone && task.State != taskNotRun {
				theme.SailBadge(c, traceStateLabel(task.State), tone)
			}
		})
	})
	if button.Clicked() {
		st.selectTask(task)
	}
}

func (u *Page) renderTraceDetail(c *ui.Context, st *TracePageState, task TraceTask) {
	theme.ApplyCardElevation(ui.Column(c.Key("trace-detail")).Grow(1).MinWidth(0).Padding(20, 22).Gap(16).
		Radius(10).Background(theme.SailBgSurface)).Children(func() {
		ui.Column(c).FillWidth().Gap(5).Children(func() {
			ui.Text(c, task.Title).FontSize(16).FontWeight(650).TextColor(theme.SailInkStrong).Selectable()
			meta := []string{}
			position := ""
			if task.Of > 1 {
				position = i18n.T("ops.trace-task-position", task.Index, task.Of)
			}
			for _, part := range []string{traceClientName(task.Agent), task.Repo, position, telemetry.FormatTime(task.Start)} {
				if part != "" {
					meta = append(meta, part)
				}
			}
			ui.Text(c, strings.Join(meta, " · ")).FontSize(12.5).TextColor(theme.SailInkMuted).SingleLine()
		})
		ui.Row(c).FillWidth().Wrap().Gap(10).Children(func() {
			first := "—"
			if !task.FirstSuccess.IsZero() {
				first = traceDuration(task.FirstSuccess.Sub(task.Start))
			}
			errors := i18n.T("ops.trace-no-errors")
			if task.Errors > 0 {
				errors = i18n.T("ops.trace-errors-count", task.Errors)
			}
			theme.LogsMetricTile(c, i18n.T("ops.trace-result-label"), traceStateLabel(task.State), i18n.T("ops.trace-steps-count", len(task.Requests)), false)
			theme.LogsMetricTile(c, i18n.T("ops.trace-first-success"), first, i18n.T("ops.trace-total", traceDuration(task.End.Sub(task.Start))), true)
			theme.LogsMetricTile(c, i18n.T("ops.trace-attempt-counts"), fmt.Sprintf("%d / %d / %d", task.Discover, task.Schema, task.Invoke), errors, true)
		})
		ui.Column(c).FillWidth().Gap(8).Children(func() {
			ui.Row(c).FillWidth().Wrap().Gap(6).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Text(c, i18n.T("ops.trace-timeline")).FontSize(13).FontWeight(600).TextColor(theme.SailInkStrong)
			})
			ui.Row(c).FillWidth().Wrap().Gap(12).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
				ui.Row(c).Gap(12).AlignItems(ui.Center).Children(func() {
					for _, item := range []struct {
						color ui.Color
						label string
					}{
						{traceOpColor("discover"), i18n.T("ops.verb-discover")},
						{traceOpColor("schema"), i18n.T("ops.verb-schema")},
						{traceOpColor("invoke"), i18n.T("ops.verb-invoke")},
						{theme.SailDangerInk, i18n.T("ops.status-error")},
						{theme.SailSuccessBorder, i18n.T("ops.trace-legend-gateway")},
						{theme.SailWarningInk, i18n.T("ops.trace-legend-gateway-slow")},
						{theme.SailAccentBorder, i18n.T("ops.trace-legend-batch")},
					} {
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							ui.Box(c).Width(8).Height(8).Radius(2).Background(item.color)
							ui.Text(c, item.label).FontSize(11.5).TextColor(theme.SailInkMuted).SingleLine()
						})
					}
				})
			})
			renderTraceWaterfall(c, st, task)
		})
		u.renderTraceStepDrawer(c, st, task)
		renderTraceEnding(c, task)
	})
}

func traceOpColor(op string) ui.Color {
	switch op {
	case "discover":
		return theme.SailAccent
	case "schema":
		return theme.SailInkFaint
	case "invoke":
		return theme.SailSuccessInk
	case "upstream.call":
		return theme.SailSuccessBorder
	default:
		return theme.SailAccentBorder
	}
}
