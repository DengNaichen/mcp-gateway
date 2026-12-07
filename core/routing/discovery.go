package routing

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// Discover routes an already authorized candidate set. It does not read process
// configuration, take locks, assign IDs or record activity.
func Discover(ctx context.Context, client Client, req Request, servers map[string]Server, eligible []Tool, maxTools int, opts Options) (Result, error) {
	return (*BM25Index)(nil).Discover(ctx, client, req, servers, eligible, maxTools, opts)
}

// Discover routes an authorized subset of the indexed catalog. A nil index
// supports callers that supply standalone candidate sets.
func (idx *BM25Index) Discover(ctx context.Context, client Client, req Request, servers map[string]Server, eligible []Tool, maxTools int, opts Options) (Result, error) {
	result := Result{Status: "no_match", Tools: []Selection{}, Eligible: len(eligible)}
	if strings.TrimSpace(req.Intent) == "" {
		return result, invalid("请描述你需要完成的任务")
	}
	if len(req.Intent)+len(req.Context) > 24000 {
		return result, invalid("任务和上下文合计不能超过 24 KB")
	}
	if len(eligible) == 0 {
		result.Summary = "当前身份下没有已启用的可用工具"
		return result, nil
	}
	if opts.Local {
		return idx.selectLocal(ctx, req, eligible, maxTools, result), nil
	}
	var serviceUsage Usage
	if opts.Hierarchical && len(req.Services) == 0 {
		chosen, usage, err := SelectServices(ctx, client, req, servers, eligible)
		if err != nil {
			return result, err
		}
		serviceUsage = usage
		if len(chosen) > 0 {
			result.Servers = chosen
			eligible = toolsOfServices(eligible, chosen)
		}
	}
	threshold := opts.BM25Threshold
	if threshold <= 0 {
		threshold = DefaultBM25Threshold
	}
	if opts.BM25 && len(eligible) > threshold {
		topK := opts.BM25TopK
		if topK <= 0 {
			topK = DefaultBM25TopK
		}
		finish := startBM25Stage(ctx, len(eligible), topK)
		hits := idx.Recall(req, eligible, topK)
		if len(hits) > 0 {
			eligible = hits
		}
		finish(len(eligible), len(hits) == 0)
	}
	decision, usage, err := SelectTools(ctx, client, maxTools, req, eligible, opts)
	if err != nil {
		return result, err
	}
	result.Decided = true
	result.Status, result.Summary, result.Question = decision.Status, decision.Summary, decision.Question
	result.Usage.PromptTokens, result.Usage.CompletionTokens = serviceUsage.PromptTokens+usage.PromptTokens, serviceUsage.CompletionTokens+usage.CompletionTokens
	if !slices.Contains([]string{"selected", "no_match", "needs_context"}, decision.Status) {
		return result, badResponse("模型返回了不支持的 status", nil)
	}
	if len(decision.Tools) > maxTools {
		return result, badResponse("模型返回的工具数量超过配置上限", nil)
	}
	seen := map[string]bool{}
	for _, choice := range decision.Tools {
		i := slices.IndexFunc(eligible, func(t Tool) bool { return t.ID == choice.ID })
		if i < 0 || seen[choice.ID] {
			return result, badResponse("模型返回了候选集之外或重复的工具 ID", nil)
		}
		seen[choice.ID] = true
		result.Tools = append(result.Tools, Selection{Tool: eligible[i], Reason: choice.Reason})
	}
	if result.Status == "selected" && len(result.Tools) == 0 {
		return result, badResponse("模型选择状态为 selected，但未返回工具", nil)
	}
	if result.Status != "selected" && len(result.Tools) != 0 {
		return result, badResponse("模型的 status 与工具列表不一致", nil)
	}
	if result.Status == "needs_context" && result.Question == "" {
		return result, badResponse("模型请求补充上下文，但未返回问题", nil)
	}

	return result, nil
}

func (idx *BM25Index) selectLocal(ctx context.Context, req Request, eligible []Tool, maxTools int, result Result) Result {
	finish := startBM25Stage(ctx, len(eligible), maxTools)
	query := describeLocalQuery(req.Intent, eligible)
	hits := idx.recall(req, eligible, maxTools, &query)
	seen := make(map[string]bool, len(hits))
	for _, tool := range hits {
		seen[tool.ID] = true
		result.Tools = append(result.Tools, Selection{Tool: tool, Reason: "BM25F 关键词匹配"})
	}
	fallback := len(eligible) <= maxTools && len(hits) < len(eligible) &&
		(len(hits) != 0 || !query.actionSeen || query.serviceOnly)
	if fallback {
		for _, tool := range eligible {
			if !seen[tool.ID] {
				result.Tools = append(result.Tools, Selection{Tool: tool, Reason: "候选工具数在返回上限内"})
			}
		}
	}
	finish(len(result.Tools), fallback)
	if len(result.Tools) == 0 {
		result.Summary = "未匹配到工具。请使用简短的英文关键词，或通过 services 指定服务后重试。"
	} else {
		result.Status = "selected"
		result.Summary = fmt.Sprintf("本地路由返回 %d 个工具", len(result.Tools))
	}
	return result
}
