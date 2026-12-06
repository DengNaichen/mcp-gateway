package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"

	"github.com/egoist/mygo/ui"
)

type LogsMatchedTool struct {
	ID          string
	Name        string
	ServerID    string
	Description string
	Reason      string
	ReadOnly    bool
	HasReadOnly bool
}

type LogsParsedScope struct {
	Agent        string
	RepoID       string
	RepoName     string
	Kind         string
	Root         string
	GitCommonDir string
	RemoteHint   string
	MatchedRule  string
	Status       string
}

type LogsParsedDetail struct {
	Model         string
	Summary       string
	Question      string
	Error         string
	Eligible      *int
	PromptTokens  *int
	OutputTokens  *int
	Servers       []string
	Tools         []LogsMatchedTool
	ToolID        string
	Fields        []string
	Client        string
	Method        string
	AgentToolName string
	Scope         *LogsParsedScope
	DetailJSON    string
	FullEventJSON string
}

func LogsIsErrorStatus(status string) bool {
	return status == "error" || status == "failed"
}

func LogsIsUnmatchedStatus(status string) bool {
	return status == "no_match" || status == "needs_context"
}

func LogsStatusDotColor(status string) ui.Color {
	switch {
	case LogsIsErrorStatus(status):
		return theme.SailDangerInk
	case LogsIsUnmatchedStatus(status):
		return theme.SailWarningInk
	default:
		return theme.SailSuccessInk
	}
}

func LogsParseEventDetail(ev apitypes.Event, toolByID map[string]apitypes.Tool) LogsParsedDetail {
	var out LogsParsedDetail

	detailAny := logsParseDetailPayload(ev.Detail)
	if len(ev.Detail) == 0 {
		out.DetailJSON = "{}"
	} else if detailAny != nil {
		out.DetailJSON = telemetry.PrettyJSON(detailAny)
	} else {
		out.DetailJSON = string(ev.Detail)
	}
	out.FullEventJSON = logsBuildFullEventJSON(ev, detailAny)

	m, ok := detailAny.(map[string]any)
	if !ok || m == nil {
		return out
	}

	logsParseDetailScalars(m, &out)
	out.Scope = logsParseDetailScope(m["scope"])
	out.Servers = logsParseStringList(m, "servers")
	out.Fields = logsParseStringList(m, "fields")
	if rawTools, ok := m["tools"].([]any); ok {
		out.Tools = logsParseMatchedTools(rawTools, toolByID)
	}

	return out
}

func logsParseDetailPayload(raw []byte) any {
	if len(raw) == 0 {
		return nil
	}
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return nil
	}
	return v
}

func logsBuildFullEventJSON(ev apitypes.Event, detailAny any) string {
	fullEnvelope := map[string]any{
		"id":          ev.ID,
		"time":        ev.Time,
		"kind":        ev.Kind,
		"status":      ev.Status,
		"title":       ev.Title,
		"duration_ms": ev.DurationMS,
	}
	for k, v := range map[string]string{
		"repo_id":     ev.RepoID,
		"service_id":  ev.ServiceID,
		"protocol":    ev.Protocol,
		"action":      ev.Action,
		"decision":    ev.Decision,
		"rule_id":     ev.RuleID,
		"approval_id": ev.ApprovalID,
		"skill_id":    ev.SkillID,
	} {
		if v != "" {
			fullEnvelope[k] = v
		}
	}
	if detailAny != nil {
		fullEnvelope["detail"] = detailAny
	}
	return telemetry.PrettyJSON(fullEnvelope)
}

func logsStringField(m map[string]any, key string) string {
	if v, ok := m[key].(string); ok {
		return strings.TrimSpace(v)
	}
	return ""
}

func logsParseDetailScalars(m map[string]any, out *LogsParsedDetail) {
	out.Model = logsStringField(m, "model")
	out.Summary = logsStringField(m, "summary")
	out.Question = logsStringField(m, "question")
	if v, ok := m["error"]; ok && v != nil {
		errStr := strings.TrimSpace(fmt.Sprint(v))
		if errStr != "" && errStr != "<nil>" {
			out.Error = errStr
		}
	}
	if v, ok := telemetry.JsonFloat(m["eligible"]); ok {
		iv := int(v)
		out.Eligible = &iv
	}
	if v, ok := telemetry.JsonFloat(m["prompt_tokens"]); ok {
		iv := int(v)
		out.PromptTokens = &iv
	}
	if v, ok := telemetry.JsonFloat(m["output_tokens"]); ok {
		iv := int(v)
		out.OutputTokens = &iv
	}
	out.ToolID = logsStringField(m, "tool_id")
	out.Client = logsStringField(m, "client")
	out.Method = logsStringField(m, "method")
	out.AgentToolName = logsStringField(m, "tool")
}

func logsParseDetailScope(raw any) *LogsParsedScope {
	rawScope, ok := raw.(map[string]any)
	if !ok || len(rawScope) == 0 {
		return nil
	}
	sc := &LogsParsedScope{
		Agent:        logsStringField(rawScope, "agent"),
		RepoID:       logsStringField(rawScope, "repo_id"),
		RepoName:     logsStringField(rawScope, "repo_name"),
		Kind:         logsStringField(rawScope, "kind"),
		Root:         logsStringField(rawScope, "root"),
		GitCommonDir: logsStringField(rawScope, "git_common_dir"),
		RemoteHint:   logsStringField(rawScope, "remote_hint"),
		MatchedRule:  logsStringField(rawScope, "matched_rule"),
		Status:       logsStringField(rawScope, "status"),
	}
	if sc.Root == "" {
		sc.Root = logsStringField(rawScope, "cwd")
	}
	if sc.Status == "" {
		sc.Status = logsStringField(rawScope, "context_status")
	}
	if sc.Agent != "" || sc.RepoID != "" || sc.RepoName != "" || sc.Root != "" || sc.MatchedRule != "" || sc.Status != "" {
		return sc
	}
	return nil
}

func logsParseStringList(m map[string]any, key string) []string {
	raw, ok := m[key].([]any)
	if !ok {
		return nil
	}
	var out []string
	for _, item := range raw {
		if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
			out = append(out, strings.TrimSpace(s))
		}
	}
	return out
}

func logsParseMatchedTools(rawTools []any, toolByID map[string]apitypes.Tool) []LogsMatchedTool {
	out := make([]LogsMatchedTool, 0, len(rawTools))
	for _, raw := range rawTools {
		switch item := raw.(type) {
		case string:
			if mt, ok := logsParseMatchedToolString(item, toolByID); ok {
				out = append(out, mt)
			}
		case map[string]any:
			if mt, ok := logsParseMatchedToolMap(item, toolByID); ok {
				out = append(out, mt)
			}
		}
	}
	return out
}

func logsEnrichMatchedTool(mt *LogsMatchedTool, toolByID map[string]apitypes.Tool) {
	if reg, exists := toolByID[mt.ID]; exists {
		if mt.Name == "" {
			mt.Name = reg.Name
		}
		if mt.ServerID == "" {
			mt.ServerID = reg.ServerID
		}
		if mt.Description == "" {
			mt.Description = reg.Description
		}
		if !mt.HasReadOnly {
			mt.ReadOnly = reg.ReadOnly
			mt.HasReadOnly = true
		}
		return
	}
	if mt.ServerID == "" && strings.Contains(mt.ID, ".") {
		parts := strings.SplitN(mt.ID, ".", 2)
		mt.ServerID = parts[0]
		if mt.Name == "" {
			mt.Name = parts[1]
		}
	}
}

func logsParseMatchedToolString(raw string, toolByID map[string]apitypes.Tool) (LogsMatchedTool, bool) {
	id := strings.TrimSpace(raw)
	if id == "" {
		return LogsMatchedTool{}, false
	}
	mt := LogsMatchedTool{ID: id}
	logsEnrichMatchedTool(&mt, toolByID)
	if mt.Name == "" {
		mt.Name = id
	}
	return mt, true
}

func logsParseMatchedToolMap(item map[string]any, toolByID map[string]apitypes.Tool) (LogsMatchedTool, bool) {
	var mt LogsMatchedTool
	if s, ok := item["id"].(string); ok {
		mt.ID = strings.TrimSpace(s)
	} else if s, ok := item["tool_id"].(string); ok {
		mt.ID = strings.TrimSpace(s)
	}
	mt.Name = logsStringField(item, "name")
	mt.ServerID = logsStringField(item, "server_id")
	mt.Description = logsStringField(item, "description")
	mt.Reason = logsStringField(item, "reason")
	if ro, ok := item["read_only"].(bool); ok {
		mt.ReadOnly = ro
		mt.HasReadOnly = true
	}
	logsEnrichMatchedTool(&mt, toolByID)
	if mt.ID != "" || mt.Name != "" {
		return mt, true
	}
	return LogsMatchedTool{}, false
}

func hasSegmentPathPrefix(target, anchor string) bool {
	t := filepath.Clean(strings.TrimSpace(target))
	a := filepath.Clean(strings.TrimSpace(anchor))
	if t == "" || a == "" || a == "." || t == "." {
		return false
	}
	if t == a {
		return true
	}
	sep := string(filepath.Separator)
	if strings.HasSuffix(a, sep) {
		return strings.HasPrefix(t, a)
	}
	return strings.HasPrefix(t, a+sep)
}

func LogsMatchedBoundRepo(state *apitypes.Bootstrap, sc LogsParsedScope) *apitypes.Repository {
	if state == nil {
		return nil
	}
	repos := state.Scopes.Repositories
	if repo := logsFindRepoByID(repos, sc.RepoID); repo != nil {
		return repo
	}
	effectiveCommonDir, isGit := logsEffectiveGitScope(state.Scopes.Observed, sc)
	if isGit {
		return logsMatchGitRepo(repos, effectiveCommonDir, sc.Root)
	}
	return logsMatchRootPrefixRepo(repos, sc.Root)
}

func logsFindRepoByID(repos []apitypes.Repository, repoID string) *apitypes.Repository {
	if repoID == "" || repoID == "*" {
		return nil
	}
	for i := range repos {
		if repos[i].ID == repoID {
			return &repos[i]
		}
	}
	return nil
}

func logsEffectiveGitScope(observed []apitypes.ObservedRepo, sc LogsParsedScope) (commonDir string, isGit bool) {
	commonDir = sc.GitCommonDir
	kind := sc.Kind
	if commonDir == "" && sc.Root != "" {
		for _, obs := range observed {
			if obs.Root != sc.Root {
				continue
			}
			if obs.GitCommonDir != "" {
				commonDir = obs.GitCommonDir
			}
			if kind == "" && obs.Kind != "" {
				kind = obs.Kind
			}
			break
		}
	}
	return commonDir, kind == "git" || commonDir != ""
}

func logsMatchGitRepo(repos []apitypes.Repository, commonDir, root string) *apitypes.Repository {
	for i := range repos {
		repo := &repos[i]
		if commonDir != "" && slices.Contains(repo.GitCommonDirs, commonDir) {
			return repo
		}
		if commonDir == "" && root != "" && repoHasDotGitAtRoot(repo.GitCommonDirs, root) {
			return repo
		}
	}
	return nil
}

func repoHasDotGitAtRoot(commonDirs []string, root string) bool {
	for _, cd := range commonDirs {
		if filepath.Base(cd) == ".git" && filepath.Dir(cd) == root {
			return true
		}
	}
	return false
}

func logsMatchRootPrefixRepo(repos []apitypes.Repository, root string) *apitypes.Repository {
	if root == "" {
		return nil
	}
	var best *apitypes.Repository
	bestLen := -1
	for i := range repos {
		repo := &repos[i]
		for _, rp := range repo.RootPaths {
			if hasSegmentPathPrefix(root, rp) && len(rp) > bestLen {
				best = repo
				bestLen = len(rp)
			}
		}
	}
	return best
}

func LogsResolveReplayRepoKey(state *apitypes.Bootstrap, sc LogsParsedScope) string {
	if repo := LogsMatchedBoundRepo(state, sc); repo != nil {
		return repo.ID
	}
	if sc.RepoID != "" && sc.RepoID != "*" {
		return sc.RepoID
	}
	if sc.RepoID == "*" || sc.Root != "" || sc.Agent != "" {
		return "*"
	}
	return ""
}

// SaveRepoRequestFromLogScope builds a repository binding request from a parsed
// log scope, reusing verified GitCommonDir and RemoteHint from observed repos.
func SaveRepoRequestFromLogScope(state *apitypes.Bootstrap, sc LogsParsedScope) apitypes.SaveRepositoryRequest {
	name := strings.TrimSpace(sc.RepoName)
	if name == "" && sc.Root != "" {
		name = filepath.Base(sc.Root)
	}
	in := apitypes.SaveRepositoryRequest{Name: name}
	if state != nil {
		for _, obs := range state.Scopes.Observed {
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
	return in
}
