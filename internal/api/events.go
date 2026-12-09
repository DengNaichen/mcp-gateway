package api

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func (g *server) registerEvents(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/events", func(w http.ResponseWriter, r *http.Request) {
		respond(w, 200, mapSlice(g.activity.Recent(), wireEvent))
	})
	mux.HandleFunc("GET /api/events/query", func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		filter := activity.Filter{
			RequestHost: q.Get("request_host"), Since: q.Get("since"), Until: q.Get("until"),
			RepoID: q.Get("repo_id"), ServiceID: q.Get("service_id"),
			Protocol: q.Get("protocol"), Decision: q.Get("decision"), Status: q.Get("status"),
			Query: q.Get("q"), Before: q.Get("before"), Action: q.Get("action"), SkillID: q.Get("skill_id"),
			Kind: q.Get("kind"), RuleID: q.Get("rule_id"), ApprovalID: q.Get("approval_id"), After: q.Get("after"),
		}
		if q.Has("has_trace") {
			hasTrace, err := strconv.ParseBool(q.Get("has_trace"))
			if err != nil {
				fail(w, invalid("has_trace 必须为布尔值"))
				return
			}
			filter.HasTrace = hasTrace
		}
		if q.Has("limit") {
			limit, err := strconv.Atoi(q.Get("limit"))
			if err != nil || limit < 1 {
				fail(w, invalid("limit 必须为正整数"))
				return
			}
			filter.Limit = limit
		}
		page, err := g.activity.Query(filter)
		if errors.Is(err, activity.ErrInvalidQuery) {
			fail(w, invalid("since、until 必须为 RFC3339Nano 时间戳；before 必须为 RFC3339Nano 时间戳或 time|id 游标；after 还可以是上一页返回的 next_cursor"))
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		respond(w, http.StatusOK, apitypes.EventPage{
			Items: mapSlice(page.Items, wireEvent), NextCursor: page.NextCursor, HasMore: page.HasMore,
		})
	})
	mux.HandleFunc("GET /api/events/{id}", func(w http.ResponseWriter, r *http.Request) {
		event, err := g.activity.Event(r.PathValue("id"))
		if errors.Is(err, activity.ErrNotFound) {
			err = fault.WithCode(fault.New(fault.NotFound, "事件不存在", nil), "event_not_found")
		}
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		respond(w, http.StatusOK, wireEvent(event))
	})
}
