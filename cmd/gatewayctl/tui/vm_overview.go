package tui

import (
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"gatewaylab/internal/apitypes"
)

// overviewKPIs are the four Overview counters.
type overviewKPIs struct {
	Requests, Errors     int
	PulseAvailable       bool
	DiscoverTotal        int
	DiscoverHits         int
	DiscoverP50          int64
	ReadyServices, Total int
	Checking             bool
	EnabledTools         int
}

// computeKPIs derives the counters. Request volume uses the pulse's own
// bucket semantics; discovery is measured over the loaded activity window;
// readiness and open tools count non-demo sources only.
func computeKPIs(pulse []apitypes.PulseBucket, events []apitypes.Event, buckets [bucketCount][]serviceRow) overviewKPIs {
	k := overviewKPIs{PulseAvailable: len(pulse) > 0}
	for _, b := range pulse {
		k.Requests += b.Total
		k.Errors += b.Error
	}
	var lat []int64
	for _, ev := range events {
		if ev.Kind != "discover" {
			continue
		}
		k.DiscoverTotal++
		if ev.Status == "success" {
			k.DiscoverHits++
		}
		lat = append(lat, ev.DurationMS)
	}
	if len(lat) > 0 {
		slices.Sort(lat)
		k.DiscoverP50 = lat[len(lat)/2]
	}
	for b, rows := range buckets {
		if bucket(b) == bucketDisabled {
			continue
		}
		k.Total += len(rows)
		for _, r := range rows {
			if r.Ready.Checking {
				k.Checking = true
			}
			if bucket(b) == bucketReady {
				k.ReadyServices++
			}
			if r.Server.Enabled {
				for _, t := range r.Tools {
					if t.Enabled {
						k.EnabledTools++
					}
				}
			}
		}
	}
	return k
}

const sparkLevels = "▁▂▃▄▅▆▇█"

// sparkline renders one mark per bucket: a baseline dot for zero and eight
// levels quantized against the visible maximum. When w is narrower than the
// bucket count, neighboring buckets are summed. errs marks buckets with errors.
func sparkline(pulse []apitypes.PulseBucket, w int) (bars, errs string) {
	if len(pulse) == 0 || w <= 0 {
		return strings.Repeat("-", max(min(w, 48), 0)), ""
	}
	merged := pulse
	for len(merged) > w {
		var next []apitypes.PulseBucket
		for i := 0; i < len(merged); i += 2 {
			b := merged[i]
			if i+1 < len(merged) {
				b.Total += merged[i+1].Total
				b.Error += merged[i+1].Error
				b.End = merged[i+1].End
			}
			next = append(next, b)
		}
		merged = next
	}
	peak := 0
	for _, b := range merged {
		peak = max(peak, b.Total)
	}
	levels := []rune(sparkLevels)
	var bb, eb strings.Builder
	for _, b := range merged {
		switch {
		case b.Total <= 0:
			bb.WriteRune('·')
		default:
			idx := (b.Total*len(levels) - 1) / peak
			bb.WriteRune(levels[min(max(idx, 0), len(levels)-1)])
		}
		if b.Error > 0 {
			eb.WriteRune('!')
		} else {
			eb.WriteRune(' ')
		}
	}
	return bb.String(), eb.String()
}

// pulseRange labels the pulse window from its actual bucket bounds.
func pulseRange(pulse []apitypes.PulseBucket) (string, string) {
	if len(pulse) == 0 {
		return "", ""
	}
	return pulse[0].Start.Local().Format("15:04"), pulse[len(pulse)-1].End.Local().Format("15:04")
}

type toolCount struct {
	Tool   string
	Calls  int
	Errors int
}

// topTools ranks executed tools in the loaded window.
func topTools(events []apitypes.Event, n int) []toolCount {
	counts := map[string]*toolCount{}
	for _, ev := range events {
		if ev.Kind != "invoke" || ev.Title == "" {
			continue
		}
		c := counts[ev.Title]
		if c == nil {
			c = &toolCount{Tool: ev.Title}
			counts[ev.Title] = c
		}
		c.Calls++
		if isErrorStatus(ev.Status) {
			c.Errors++
		}
	}
	out := make([]toolCount, 0, len(counts))
	for _, c := range counts {
		out = append(out, *c)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Calls != out[j].Calls {
			return out[i].Calls > out[j].Calls
		}
		return out[i].Tool < out[j].Tool
	})
	return out[:min(n, len(out))]
}

// isHandshake reports MCP transport records (initialize, tools/list, ...)
// that the request ledger hides by default.
func isHandshake(ev apitypes.Event) bool {
	if isMetaToolEvent(ev.Kind) || ev.Kind == "cli" || ev.Kind == "approval" {
		return false
	}
	if ev.Kind == "agent" || ev.Kind == "mcp" || ev.Kind == "agent_tool" {
		t := strings.ToLower(ev.Title)
		for _, h := range []string{"initialize", "tools/list", "notifications/", "ping", "prompts/list", "resources/list"} {
			if strings.HasPrefix(t, h) || strings.Contains(t, " "+h) {
				return true
			}
		}
	}
	return false
}

// pendingApprovals returns pending approvals ordered by soonest expiry, with
// unknown expiry last.
func pendingApprovals(all []apitypes.Approval) []apitypes.Approval {
	var out []apitypes.Approval
	for _, a := range all {
		if a.Status == "pending" {
			out = append(out, a)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, iok := parseTime(out[i].PendingExpiresAt)
		tj, jok := parseTime(out[j].PendingExpiresAt)
		switch {
		case iok && jok:
			return ti.Before(tj)
		default:
			return iok && !jok
		}
	})
	return out
}

// newestPending returns the most recently created pending approval.
func newestPending(all []apitypes.Approval) (apitypes.Approval, bool) {
	var best apitypes.Approval
	var bestAt time.Time
	found := false
	for _, a := range all {
		if a.Status != "pending" {
			continue
		}
		at, _ := parseTime(a.CreatedAt)
		if !found || at.After(bestAt) {
			best, bestAt, found = a, at, true
		}
	}
	return best, found
}

func parseTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	return t, err == nil
}

// ttlLabel renders a countdown such as "27m 42s left", "expired" or, when
// the expiry is unknown, "verify status".
func ttlLabel(expiresAt string, now time.Time) (string, bool) {
	t, ok := parseTime(expiresAt)
	if !ok {
		return "verify status", false
	}
	left := t.Sub(now)
	if left <= 0 {
		return "expired", true
	}
	left = left.Truncate(time.Second)
	m, s := int(left.Minutes()), int(left.Seconds())%60
	if m >= 60 {
		return (time.Duration(m) * time.Minute).String() + " left", false
	}
	if m > 0 {
		return itoa(m) + "m " + itoa(s) + "s left", false
	}
	return itoa(s) + "s left", false
}

func itoa(n int) string { return strconv.Itoa(n) }
