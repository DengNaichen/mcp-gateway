package gateway

import (
	"log/slog"
	"os"

	"github.com/DengNaichen/mcp-gateway/internal/antigravitytrace"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/store"
)

func backfillAntigravityTraces(storage *store.Store) error {
	calls, done, err := storage.AntigravityTraceBackfill()
	if err != nil || done {
		return err
	}
	var groups map[string]string
	if len(calls) > 0 {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		history := make([]antigravitytrace.HistoricalCall, 0, len(calls))
		for _, call := range calls {
			history = append(history, antigravitytrace.HistoricalCall(call))
		}
		groups, err = antigravitytrace.MatchHistory(home, buildinfo.Current().Slug, history)
		if err != nil {
			return err
		}
	}
	backup, err := storage.FinishAntigravityTraceBackfill(groups)
	if err == nil && len(groups) > 0 {
		slog.Info("backfilled Antigravity trace groups", "calls", len(groups), "backup", backup)
	}
	return err
}
