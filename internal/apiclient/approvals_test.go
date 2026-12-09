package apiclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestApprovalClient(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method + " " + r.URL.Path {
		case "GET /api/approvals":
			if r.URL.Query().Get("status") != "pending" || r.URL.Query().Get("limit") != "10" {
				t.Errorf("wrong filter: %s", r.URL.RawQuery)
			}
			_, _ = w.Write([]byte(`[{"id":"apv_fixture","status":"pending"}]`))
		case "POST /api/approvals/apv_fixture/approve", "POST /api/approvals/apv_fixture/deny":
			var in apitypes.ApprovalDecisionRequest
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil || in.Note != "reviewed" {
				t.Errorf("decision: %+v %v", in, err)
			}
			_, _ = w.Write([]byte(`{"id":"apv_fixture","decided_by":"local_admin"}`))
		case "POST /api/invoke":
			var in apitypes.InvokeRequest
			if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
				t.Error(err)
			}
			if in.ApprovalID == "" {
				w.WriteHeader(http.StatusAccepted)
				_, _ = w.Write([]byte(`{"status":"approval_required","approval":{"approval_id":"apv_fixture","expires_in":1800}}`))
			} else {
				if in.ApprovalID != "apv_fixture" {
					t.Errorf("wrong approval: %s", in.ApprovalID)
				}
				_, _ = w.Write([]byte(`{"data":"done"}`))
			}
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c := New(srv.URL)
	req := apitypes.InvokeRequest{ToolID: "svc.change"}
	r, err := c.Invoke(t.Context(), req)
	if err != nil || r.Approval == nil || r.Status != "approval_required" {
		t.Fatalf("202 result: %+v %v", r, err)
	}
	req.ApprovalID = r.Approval.ApprovalID
	rows, err := c.Approvals(t.Context(), "pending", 10)
	if err != nil || len(rows) != 1 || rows[0].ID != req.ApprovalID {
		t.Fatalf("list: %+v %v", rows, err)
	}
	note := apitypes.ApprovalDecisionRequest{Note: "reviewed"}
	for _, decide := range []func(context.Context, string, apitypes.ApprovalDecisionRequest) (apitypes.Approval, error){c.Approve, c.Deny} {
		if a, err := decide(t.Context(), req.ApprovalID, note); err != nil || a.DecidedBy != "local_admin" {
			t.Fatalf("decision: %+v %v", a, err)
		}
	}
	r, err = c.Invoke(t.Context(), req)
	if err != nil || r.Data != "done" || r.Approval != nil {
		t.Fatalf("200 result: %+v %v", r, err)
	}
}

func TestPendingApprovalsFollowsLastID(t *testing.T) {
	pages := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		pages++
		if r.URL.Query().Get("status") != "pending" {
			t.Error("missing pending filter")
		}
		var rows []apitypes.Approval
		switch r.URL.Query().Get("before_id") {
		case "":
			for i := range 200 {
				rows = append(rows, apitypes.Approval{ID: fmt.Sprint(i)})
			}
		case "199":
			rows = []apitypes.Approval{{ID: "last"}}
		default:
			t.Error("unexpected cursor")
		}
		_ = json.NewEncoder(w).Encode(rows)
	}))
	defer srv.Close()
	rows, err := New(srv.URL).PendingApprovals(t.Context())
	if err != nil || len(rows) != 201 || rows[200].ID != "last" || pages != 2 {
		t.Fatalf("rows=%d pages=%d err=%v", len(rows), pages, err)
	}
}
