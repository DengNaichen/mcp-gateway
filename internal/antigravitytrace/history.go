package antigravitytrace

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

// HistoricalCall contains the event fields available before the hook signed turns.
type HistoricalCall struct {
	ID, Kind, Target string
	Start            time.Time
}

type callTarget struct{ kind, target string }

type plannedCall struct {
	target      callTarget
	start, stop time.Time
	group       string
}

type plannerStep struct {
	stepMetadata
	Calls []struct {
		Name string          `json:"name"`
		Args json.RawMessage `json:"args"`
	} `json:"tool_calls"`
}

type toolArguments struct {
	Intent string `json:"intent"`
	ToolID string `json:"tool_id"`
}

// MatchHistory finds a group for each call that matches exactly one user turn.
// The old events did not carry a host call ID, so time and tool targets must agree.
func MatchHistory(home, slug string, calls []HistoricalCall) (map[string]string, error) {
	if len(calls) == 0 {
		return nil, nil
	}
	root, err := os.OpenRoot(filepath.Join(home, ".gemini"))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = root.Close() }()

	byTarget := make(map[callTarget][]plannedCall)
	for _, call := range calls {
		byTarget[callTarget{call.Kind, strings.TrimSpace(call.Target)}] = nil
	}
	// get_tool_schema was advertised by older gateways and may appear in history.
	eager := regexp.MustCompile(strings.Replace(workspace.AntigravityEagerToolMatcher(slug), "discover_tools|invoke_tool", "discover_tools|invoke_tool|get_tool_schema", 1))
	for _, app := range []string{antigravityApp, antigravityCLI, antigravityIDE} {
		logs, err := fs.Glob(root.FS(), app+"/brain/*/.system_generated/logs")
		if err != nil {
			return nil, err
		}
		for _, dir := range logs {
			name := path.Join(dir, fullTranscriptFile)
			info, err := root.Lstat(filepath.FromSlash(name))
			if errors.Is(err, fs.ErrNotExist) {
				name = path.Join(dir, transcriptFile)
				info, err = root.Lstat(filepath.FromSlash(name))
			}
			if err != nil || !info.Mode().IsRegular() {
				continue
			}
			log, err := root.Open(filepath.FromSlash(name))
			if err != nil {
				continue
			}
			session := path.Base(path.Dir(path.Dir(dir)))
			plans, err := readPlans(log, slug, session, eager, byTarget)
			_ = log.Close()
			if err != nil {
				continue
			}
			for _, plan := range plans {
				byTarget[plan.target] = append(byTarget[plan.target], plan)
			}
		}
	}

	groups := make(map[string]string)
	for _, call := range calls {
		group := uniqueGroup(call.Start, byTarget[callTarget{call.Kind, strings.TrimSpace(call.Target)}])
		if group != "" {
			groups[call.ID] = group
		}
	}
	return groups, nil
}

func uniqueGroup(start time.Time, plans []plannedCall) string {
	var group string
	for _, plan := range plans {
		if start.Before(plan.start) || !start.Before(plan.stop) {
			continue
		}
		if group != "" && group != plan.group {
			return ""
		}
		group = plan.group
	}
	return group
}

func readPlans(log io.Reader, slug, session string, eager *regexp.Regexp, targets map[callTarget][]plannedCall) ([]plannedCall, error) {
	scanner := bufio.NewScanner(log)
	scanner.Buffer(nil, 8<<20)
	scanner.Split(func(data []byte, atEOF bool) (int, []byte, error) {
		if end := bytes.IndexByte(data, '\n'); end >= 0 {
			return end + 1, data[:end], nil
		}
		if atEOF {
			return len(data), nil, nil
		}
		return 0, nil, nil
	})

	var plans, pending []plannedCall
	var group string
	for scanner.Scan() {
		var step plannerStep
		if err := json.Unmarshal(scanner.Bytes(), &step); err != nil {
			return nil, err
		}
		if (!step.userInput() && step.Type != "PLANNER_RESPONSE") || step.CreatedAt.IsZero() {
			continue
		}
		for _, plan := range pending {
			if !step.CreatedAt.Before(plan.start) {
				// agy writes second-resolution timestamps. If windows from
				// different turns overlap, uniqueGroup leaves the call alone.
				plan.stop = step.CreatedAt.Add(time.Second)
				plans = append(plans, plan)
			}
		}
		pending = pending[:0]
		if step.userInput() {
			group = ""
			if turn := step.turn(); turn != "" {
				group = tooltrace.TurnGroup("antigravity", session, turn)
			}
			continue
		}
		if group == "" {
			continue
		}
		for _, call := range step.Calls {
			target := historyTarget(call.Name, call.Args, slug, eager)
			if _, wanted := targets[target]; wanted {
				pending = append(pending, plannedCall{target: target, start: step.CreatedAt, group: group})
			}
		}
	}
	return plans, scanner.Err()
}

func historyTarget(name string, input json.RawMessage, slug string, eager *regexp.Regexp) callTarget {
	var op string
	var args toolArguments
	if name == workspace.AntigravityLazyToolName {
		var lazy struct {
			Server string        `json:"ServerName"`
			Tool   string        `json:"ToolName"`
			Args   toolArguments `json:"Arguments"`
		}
		if err := json.Unmarshal(input, &lazy); err != nil || (lazy.Server != slug && lazy.Server != slug+"_"+slug) {
			return callTarget{}
		}
		op, args = lazy.Tool, lazy.Args
	} else {
		match := eager.FindStringSubmatch(name)
		if len(match) != 2 || json.Unmarshal(input, &args) != nil {
			return callTarget{}
		}
		op = match[1]
	}
	switch op {
	case "discover_tools":
		return callTarget{"discover", strings.TrimSpace(args.Intent)}
	case "invoke_tool":
		return callTarget{"invoke", strings.TrimSpace(args.ToolID)}
	case "get_tool_schema":
		return callTarget{"schema", strings.TrimSpace(args.ToolID)}
	default:
		return callTarget{}
	}
}
