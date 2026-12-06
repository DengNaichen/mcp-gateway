package repos

import (
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"
)

func TestComputeToolAccess(t *testing.T) {
	prev := i18n.Current()
	i18n.Set(i18n.LangZH)
	defer i18n.Set(prev)

	readWriteTools := []apitypes.Tool{
		{ID: "svc.r1", ServerID: "svc", Name: "r1", Enabled: true, ReadOnly: true},
		{ID: "svc.r2", ServerID: "svc", Name: "r2", Enabled: true, ReadOnly: true},
		{ID: "svc.w1", ServerID: "svc", Name: "w1", Enabled: true, ReadOnly: false},
		{ID: "svc.w2", ServerID: "svc", Name: "w2", Enabled: true, ReadOnly: false},
	}
	readOnlyTools := readWriteTools[:2]
	writeOnlyTools := readWriteTools[2:]

	tests := []struct {
		name       string
		grant      apitypes.ServiceGrant
		enabled    bool
		tools      []apitypes.Tool
		wantMode   string
		wantWrites int
		wantDetail string
	}{
		{
			name:       "disabled service",
			grant:      apitypes.ServiceGrant{ServerID: "svc", Access: "rw"},
			enabled:    false,
			tools:      readWriteTools,
			wantMode:   "无可用工具",
			wantWrites: 0,
			wantDetail: "服务未启用",
		},
		{
			name:       "enabled service with no tools",
			grant:      apitypes.ServiceGrant{ServerID: "svc", Access: "rw"},
			enabled:    true,
			tools:      nil,
			wantMode:   "无可用工具",
			wantWrites: 0,
			wantDetail: "该服务暂无已启用工具",
		},
		{
			name:       "rw grant but upstream has no write tools",
			grant:      apitypes.ServiceGrant{ServerID: "svc", Access: "rw"},
			enabled:    true,
			tools:      readOnlyTools,
			wantMode:   "只读",
			wantWrites: 0,
			wantDetail: "2 读 · 上游无写",
		},
		{
			name:       "rw grant with only read tools selected",
			grant:      apitypes.ServiceGrant{ServerID: "svc", Access: "rw", ToolIDs: []string{"svc.r1"}},
			enabled:    true,
			tools:      readWriteTools,
			wantMode:   "只读",
			wantWrites: 0,
			wantDetail: "1/2 读 · 未选写工具",
		},
		{
			name:       "ro grant blocks upstream writes",
			grant:      apitypes.ServiceGrant{ServerID: "svc", Access: "ro"},
			enabled:    true,
			tools:      readWriteTools,
			wantMode:   "只读",
			wantWrites: 0,
			wantDetail: "2 读 · 仓库限制",
		},
		{
			name:       "rw grant with partial read and write subset",
			grant:      apitypes.ServiceGrant{ServerID: "svc", Access: "rw", ToolIDs: []string{"svc.r1", "svc.w1"}},
			enabled:    true,
			tools:      readWriteTools,
			wantMode:   "读写",
			wantWrites: 1,
			wantDetail: "1/2 读 · 1/2 写",
		},
		{
			name:       "rw grant on write-only upstream",
			grant:      apitypes.ServiceGrant{ServerID: "svc", Access: "rw"},
			enabled:    true,
			tools:      writeOnlyTools,
			wantMode:   "仅写",
			wantWrites: 2,
			wantDetail: "2 写",
		},
		{
			name:       "ro grant on write-only upstream yields no available tools",
			grant:      apitypes.ServiceGrant{ServerID: "svc", Access: "ro"},
			enabled:    true,
			tools:      writeOnlyTools,
			wantMode:   "无可用工具",
			wantWrites: 0,
			wantDetail: "仓库限制",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := computeToolAccess(tc.grant, tc.enabled, tc.tools)
			if got.Mode != tc.wantMode || got.Writes != tc.wantWrites || got.Detail != tc.wantDetail {
				t.Fatalf("computeToolAccess() = %+v, want {Mode:%q Writes:%d Detail:%q}",
					got, tc.wantMode, tc.wantWrites, tc.wantDetail)
			}
		})
	}
}
