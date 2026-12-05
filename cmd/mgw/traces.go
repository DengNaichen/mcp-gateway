package main

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

// The event detail is open JSON in /api. These fields are the projection used
// by the CLI; the gateway's telemetry SDK stays on the server.
type traceSpan struct {
	ID         string         `json:"span_id"`
	Parent     string         `json:"parent_span_id"`
	Name       string         `json:"name"`
	Start      time.Time      `json:"start"`
	End        time.Time      `json:"end"`
	Error      bool           `json:"error"`
	Attributes map[string]any `json:"attributes"`
}
type traceEvent struct {
	event apitypes.Event
	Error json.RawMessage `json:"error"`
	Trace struct {
		Group string      `json:"group"`
		Root  traceSpan   `json:"root"`
		Steps []traceSpan `json:"steps"`
	} `json:"trace"`
}

func readTrace(e apitypes.Event) traceEvent {
	var t traceEvent
	_ = json.Unmarshal(e.Detail, &t)
	t.event = e
	return t
}

type turn struct {
	Group    string `json:"group"`
	Title    string `json:"title"`
	Client   string `json:"client"`
	Repo     string `json:"repo"`
	Count    int    `json:"step_count"`
	Duration int64  `json:"duration_ms"`
	Outcome  string `json:"outcome"`
}

func (t *turn) add(e traceEvent) {
	root := e.Trace.Root
	if t.Title == "" || e.event.Kind == "discover" {
		t.Title = e.event.Title
	}
	agent, _ := root.Attributes["gateway.agent"].(string)
	t.Client = cmp.Or(t.Client, agent)
	t.Repo = cmp.Or(t.Repo, e.event.RepoID)
	t.Count += 1 + len(e.Trace.Steps)
	t.Duration += e.event.DurationMS
	if t.Outcome == "" {
		t.Outcome = e.event.Status
	}
	if e.event.Status == "error" || root.Error {
		t.Outcome = "error"
	}
}
func (c *command) traces(a *action) (any, error) {
	switch a.Name() {
	case "traces show":
		maxPages := a.Int("max-pages", 20, "Maximum history pages to scan")
		if err := a.parse("<group-or-event-id>"); err != nil {
			return nil, err
		}
		if *maxPages <= 0 {
			return nil, errors.New("--max-pages must be positive")
		}
		return c.showTrace(a.Arg(0), *maxPages)
	case "traces list":
		limit := a.Int("limit", 100, "Number of recent events to group (up to 500)")
		q := a.String("q", "", "Filter recent events")
		if err := a.parse(""); err != nil {
			return nil, err
		}
		if *limit < 1 || *limit > 500 {
			return nil, errors.New("--limit must be between 1 and 500")
		}
		page, err := c.client.QueryEvents(c.ctx, apitypes.EventFilter{Limit: *limit, Query: *q})
		if err != nil {
			return nil, err
		}
		positions := map[string]int{}
		turns := []turn{}
		ungrouped := 0
		for _, e := range page.Items {
			t := readTrace(e)
			group := t.Trace.Group
			if group == "" {
				ungrouped++
				continue
			}
			idx, ok := positions[group]
			if !ok {
				idx = len(turns)
				positions[group] = idx
				turns = append(turns, turn{Group: group})
			}
			turns[idx].add(t)
		}
		if c.tableMode() {
			if err := c.render(turns); err != nil {
				return nil, err
			}
			_, err := fmt.Fprintf(c.out, "Ungrouped events: %d\n", ungrouped)
			return nil, err
		}
		return result{"turns": turns, "ungrouped": ungrouped}, nil
	default:
		return nil, errors.New("unknown traces action (see traces --help)")
	}
}

func (c *command) showTrace(id string, maxPages int) (any, error) {
	group := id
	event, err := c.client.GetEvent(c.ctx, id)
	if err == nil {
		t := readTrace(event)
		group = t.Trace.Group
		if group == "" {
			return c.traceTree(id, []traceEvent{t})
		}
	} else {
		var apiErr *apiclient.APIError
		if !errors.As(err, &apiErr) || apiErr.Status != 404 {
			return nil, err
		}
	}
	// There is no group filter on /events/query. Walk history with before,
	// retaining only members of this turn, including older pages.
	var events []traceEvent
	filter := apitypes.EventFilter{Limit: 100}
	for i := range maxPages {
		previous := len(events)
		page, err := c.client.QueryEvents(c.ctx, filter)
		if err != nil {
			return nil, err
		}
		for _, e := range page.Items {
			t := readTrace(e)
			if t.Trace.Group == group {
				events = append(events, t)
			}
		}
		if !page.HasMore || previous > 0 && len(events) == previous {
			break
		}
		if i+1 == maxPages {
			if _, err := fmt.Fprintln(c.errOut, "Reached --max-pages. Older trace events may be missing."); err != nil {
				return nil, err
			}
			break
		}
		if page.NextCursor == "" || page.NextCursor == filter.Before {
			return nil, errors.New("invalid event history cursor")
		}
		filter.Before = page.NextCursor
	}
	if event.ID != "" && !slices.ContainsFunc(events, func(t traceEvent) bool { return t.event.ID == event.ID }) {
		events = append(events, readTrace(event))
	}
	if len(events) == 0 {
		return nil, errors.New("trace group or event not found in scanned history")
	}
	slices.Reverse(events)
	return c.traceTree(group, events)
}

type traceNode struct {
	Name       string          `json:"name"`
	DurationMS int64           `json:"duration_ms"`
	Attributes map[string]any  `json:"attributes,omitempty"`
	Error      bool            `json:"error,omitempty"`
	Message    json.RawMessage `json:"error_detail,omitempty"`
	EventID    string          `json:"event_id,omitempty"`
	Children   []traceNode     `json:"children,omitempty"`
}

func spanNode(s traceSpan) traceNode {
	return traceNode{Name: s.Name, DurationMS: s.End.Sub(s.Start).Milliseconds(), Attributes: s.Attributes, Error: s.Error}
}
func eventTree(t traceEvent) traceNode {
	root := spanNode(t.Trace.Root)
	root.EventID = t.event.ID
	root.Name = cmp.Or(root.Name, t.event.Kind)
	root.DurationMS = t.event.DurationMS
	root.Error = root.Error || t.event.Status == "error"
	root.Message = t.Error
	children := map[string][]traceSpan{}
	for _, s := range t.Trace.Steps {
		children[s.Parent] = append(children[s.Parent], s)
	}
	var attach func(*traceNode, string)
	attach = func(node *traceNode, id string) {
		spans := children[id]
		delete(children, id)
		for _, s := range spans {
			child := spanNode(s)
			attach(&child, s.ID)
			node.Children = append(node.Children, child)
		}
	}
	attach(&root, t.Trace.Root.ID)
	return root
}
func (c *command) traceTree(group string, events []traceEvent) (any, error) {
	roots := make([]traceNode, 0, len(events))
	for _, e := range events {
		roots = append(roots, eventTree(e))
	}
	if !c.tableMode() {
		return result{"group": group, "steps": roots}, nil
	}
	w := tabwriter.NewWriter(c.out, 0, 4, 2, ' ', 0)
	if _, err := fmt.Fprintf(w, "Turn %s\nSTEP\tMS\tCANDIDATES\tINPUT TOKENS\tOUTPUT TOKENS\tERROR\n", group); err != nil {
		return nil, err
	}
	for _, node := range roots {
		if err := printNode(w, node, 0); err != nil {
			return nil, err
		}
	}
	return nil, w.Flush()
}
func printNode(w *tabwriter.Writer, n traceNode, depth int) error {
	problem := ""
	if n.Error {
		problem = "error"
	}
	if len(n.Message) > 0 {
		problem = string(n.Message)
	}
	if _, err := fmt.Fprintf(w, "%s%s\t%d\t%s\t%s\t%s\t%s\n", strings.Repeat("  ", depth), cell(n.Name), n.DurationMS, cell(n.Attributes["gateway.candidates"]), cell(n.Attributes["gen_ai.usage.input_tokens"]), cell(n.Attributes["gen_ai.usage.output_tokens"]), cell(problem)); err != nil {
		return err
	}
	for _, child := range n.Children {
		if err := printNode(w, child, depth+1); err != nil {
			return err
		}
	}
	return nil
}
