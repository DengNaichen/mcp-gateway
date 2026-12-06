package overview

import (
	"fmt"
	"math"

	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/telemetry"
	"github.com/DengNaichen/mcp-gateway/cmd/gateway-desktop/internal/theme"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

func (u *Page) renderOverviewKPIGrid(
	c *ui.Context,
	state *apitypes.Bootstrap,
	telemetry telemetry.GatewayTelemetry,
	snap overviewSnapshot,
) {
	ui.Grid(c).Columns(4).Gap(16).FillWidth().Children(func() {
		ovRenderRequestsCard(c, telemetry)
		ovRenderSuccessRateCard(c, telemetry)
		ovRenderSavingsCard(c, telemetry, state.Settings.MaxTools)
		ovRenderServicesCard(c, snap)
	})
}

func ovRenderRequestsCard(c *ui.Context, telemetry telemetry.GatewayTelemetry) {
	ovMetricCard(c, func() {
		ui.Text(c, i18n.T("overview.metric.requests")).FontSize(12).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()

		ui.Textf(c, "%d", telemetry.SampleSize).
			FontSize(24).
			Bold().
			TextColor(theme.SailInkStrong).
			FontFeatures("tnum").
			SingleLine()

		reqHint := fmt.Sprintf(i18n.T("overview.metric.requests_hint"), telemetry.DiscoverCount, telemetry.InvokeCount)
		if telemetry.AgentCount > 0 {
			reqHint += fmt.Sprintf(i18n.T("overview.metric.requests_hint_agent"), telemetry.AgentCount)
		}
		ui.Text(c, reqHint).FontSize(12).TextColor(theme.SailInkMuted).FontFeatures("tnum").SingleLine()
	})
}

func ovRenderSuccessRateCard(c *ui.Context, telemetry telemetry.GatewayTelemetry) {
	ovMetricCard(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
			ui.Text(c, i18n.T("overview.metric.success_rate")).FontSize(12).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()
			if telemetry.ErrorCount > 0 {
				theme.SailBadge(c, fmt.Sprintf(i18n.T("overview.metric.failures"), telemetry.ErrorCount), theme.ToneDanger)
			}
		})

		rateStr := "—"
		if telemetry.SuccessRatePct != nil {
			rateStr = fmt.Sprintf("%.1f%%", *telemetry.SuccessRatePct)
		}
		ui.Text(c, rateStr).FontSize(24).Bold().TextColor(theme.SailInkStrong).FontFeatures("tnum").SingleLine()

		unmatched := telemetry.NoMatchCount + telemetry.NeedsContextCount
		var rateHint string
		switch {
		case telemetry.SampleSize == 0:
			rateHint = i18n.T("overview.metric.no_requests")
		case telemetry.ErrorCount > 0:
			rateHint = fmt.Sprintf(i18n.T("overview.metric.rate_errors"), telemetry.ErrorCount, unmatched)
		case unmatched > 0:
			rateHint = fmt.Sprintf(i18n.T("overview.metric.rate_unmatched"), unmatched)
		default:
			rateHint = i18n.T("overview.metric.rate_clean")
		}
		ui.Text(c, rateHint).FontSize(12).TextColor(theme.SailInkMuted).FontFeatures("tnum").SingleLine()
	})
}

func ovRenderSavingsCard(c *ui.Context, telemetry telemetry.GatewayTelemetry, maxTools int) {
	ovMetricCard(c, func() {
		ui.Text(c, i18n.T("overview.metric.context_savings")).FontSize(12).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()

		compStr := "—"
		if telemetry.CompressionPct != nil {
			compStr = fmt.Sprintf("~%.0f%%", math.Round(*telemetry.CompressionPct))
		}
		ui.Text(c, compStr).FontSize(24).Bold().TextColor(theme.SailInkStrong).FontFeatures("tnum").SingleLine()

		if telemetry.AvgEligible == nil || telemetry.AvgSelectedOnHit == nil {
			ui.Textf(c, i18n.T("overview.metric.max_tools"), maxTools).
				FontSize(12).
				TextColor(theme.SailInkMuted).
				FontFeatures("tnum").
				SingleLine()
			return
		}

		keptPct := max(float32(4), min(float32(100), float32(math.Round(100.0-*telemetry.CompressionPct))))
		ui.Column(c).FillWidth().Gap(6).Children(func() {
			ui.Textf(
				c,
				i18n.T("overview.metric.avg_candidates"),
				int(math.Round(*telemetry.AvgEligible)),
				*telemetry.AvgSelectedOnHit,
			).FontSize(12).TextColor(theme.SailInkMuted).FontFeatures("tnum").SingleLine()

			ui.Row(c).
				FillWidth().
				Height(4).
				Radius(999).
				Background(theme.SailBgMuted).
				Clip().
				Tooltip(fmt.Sprintf(i18n.T("overview.metric.candidates_tooltip"), int(math.Round(*telemetry.AvgEligible)), float64(keptPct))).
				Children(func() {
					ui.Box(c).WidthPercent(keptPct).FillHeight().Radius(999).Background(theme.SailAccent)
				})
		})
	})
}

func ovRenderServicesCard(c *ui.Context, snap overviewSnapshot) {
	ovMetricCard(c, func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(6).Children(func() {
			ui.Text(c, i18n.T("overview.metric.services")).FontSize(12).FontWeight(500).TextColor(theme.SailInkMuted).SingleLine()
			if snap.errServerCount > 0 {
				theme.SailBadge(c, fmt.Sprintf(i18n.T("overview.metric.services_errors"), snap.errServerCount), theme.ToneDanger)
			} else if snap.pendingServerCount > 0 {
				theme.SailBadge(c, fmt.Sprintf(i18n.T("overview.metric.services_pending"), snap.pendingServerCount), theme.ToneWarning)
			}
		})

		ui.Row(c).FillWidth().AlignItems(ui.Baseline).Gap(5).Children(func() {
			ui.Textf(c, "%d", snap.readyServerCount).
				FontSize(24).
				Bold().
				TextColor(theme.SailInkStrong).
				FontFeatures("tnum").
				SingleLine()
			ui.Textf(c, i18n.T("overview.metric.services_ready"), len(snap.realServers)).
				FontSize(13).
				FontWeight(500).
				TextColor(theme.SailInkMuted).
				FontFeatures("tnum").
				SingleLine()
		})

		svcHint := fmt.Sprintf(i18n.T("overview.metric.tools_available"), snap.enabledRealToolCount, len(snap.realTools))
		if snap.errServerCount > 0 {
			svcHint += fmt.Sprintf(i18n.T("overview.metric.tools_need_fix"), snap.errServerCount)
		} else if snap.pendingServerCount > 0 {
			svcHint += fmt.Sprintf(i18n.T("overview.metric.tools_pending"), snap.pendingServerCount)
		}
		ui.Text(c, svcHint).FontSize(12).TextColor(theme.SailInkMuted).FontFeatures("tnum").SingleLine()
	})
}

func ovMetricCard(c *ui.Context, fn func()) {
	theme.ApplyCardElevation(
		ui.Column(c).
			FillWidth().
			MinWidth(0).
			Padding(18, 20).
			Gap(8).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(fn)
}

func ovPulseStats(buckets []apitypes.PulseBucket, hoveredIdx int) (maxBucket int, readout string) {
	maxBucket = 1
	peakIdx := -1
	peakTotal := 0
	for i, b := range buckets {
		if b.Total > maxBucket {
			maxBucket = b.Total
		}
		if b.Total > 0 && b.Total >= peakTotal {
			peakIdx = i
			peakTotal = b.Total
		}
	}
	readout = i18n.T("overview.pulse.no_requests")
	if hoveredIdx >= 0 && hoveredIdx < len(buckets) {
		readout = ovFormatPulseBucket(buckets[hoveredIdx])
	} else if peakIdx >= 0 {
		readout = i18n.T("overview.pulse.peak", ovFormatPulseBucket(buckets[peakIdx]))
	}
	return maxBucket, readout
}

func ovPulseBarHeight(total, maxBucket int) float32 {
	if total <= 0 {
		return 3
	}
	if maxBucket <= 1 {
		return 42
	}
	ratio := math.Sqrt(float64(total)) / math.Sqrt(float64(maxBucket))
	return max(float32(6), min(float32(42), float32(math.Round(6.0+ratio*36.0))))
}

func ovRenderPulseBar(c *ui.Context, idx int, b apitypes.PulseBucket, maxBucket int) bool {
	slot := ui.Column(c.Key(fmt.Sprintf("ov-pulse-%d", idx))).
		Grow(1).
		MinWidth(0).
		FillHeight().
		Justify(ui.End).
		Cursor(ui.CursorPointer).
		Tooltip(ovFormatPulseBucket(b))
	isHovered := slot.Hovered()
	slot.Children(func() {
		if b.Total == 0 {
			col := theme.SailBgMuted
			if isHovered {
				col = theme.SailBorderStrong
			}
			ui.Box(c).FillWidth().Height(3).Radius(1.5).Background(col)
			return
		}

		barH := ovPulseBarHeight(b.Total, maxBucket)
		okCount := max(0, b.Total-b.Error)
		if b.Error == 0 {
			ui.Box(c).FillWidth().Height(barH).Radius(2.5, 2.5, 1.5, 1.5).Background(theme.SailSuccessInk)
			return
		}
		if okCount == 0 {
			ui.Box(c).FillWidth().Height(barH).Radius(2.5, 2.5, 1.5, 1.5).Background(theme.SailDangerInk)
			return
		}

		errH := max(float32(3), min(barH-3, float32(math.Round(float64(barH)*(float64(b.Error)/float64(b.Total))))))
		ui.Column(c).
			FillWidth().
			Height(barH).
			Radius(2.5, 2.5, 1.5, 1.5).
			Clip().
			Children(func() {
				ui.Box(c).FillWidth().Height(errH).Background(theme.SailDangerInk)
				ui.Box(c).FillWidth().Grow(1).Background(theme.SailSuccessInk)
			})
	})
	return isHovered
}

func (u *Page) renderOverviewPulseCard(
	c *ui.Context,
	ov *overviewLocalState,
	buckets []apitypes.PulseBucket,
) {
	maxBucket, readout := ovPulseStats(buckets, ov.hoveredPulseIdx)

	theme.ApplyCardElevation(
		ui.Column(c).
			FillWidth().
			Padding(14, 20).
			Gap(10).
			Radius(10).
			Background(theme.SailBgSurface),
	).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, i18n.T("overview.pulse.title")).FontSize(13.5).FontWeight(600).TextColor(theme.SailInkStrong).SingleLine()
				ui.Text(c, i18n.T("overview.pulse.subtitle")).FontSize(12).TextColor(theme.SailInkMuted).SingleLine()
			})
			ui.Text(c, readout).
				Font("monospace").
				FontSize(11.5).
				TextColor(theme.SailInkMuted).
				FontFeatures("tnum").
				SingleLine()
		})

		hoveredNow := -1
		ui.Row(c).
			FillWidth().
			Height(46).
			Padding(4, 0, 0, 0).
			Gap(3).
			AlignItems(ui.End).
			Children(func() {
				for i, b := range buckets {
					if ovRenderPulseBar(c, i, b, maxBucket) {
						hoveredNow = i
					}
				}
			})
		ov.hoveredPulseIdx = hoveredNow

		ui.Row(c).FillWidth().Justify(ui.SpaceBetween).Children(func() {
			ui.Text(c, i18n.T("overview.pulse.axis_12h")).Font("monospace").FontSize(11).TextColor(theme.SailInkFaint).SingleLine()
			ui.Text(c, i18n.T("overview.pulse.axis_6h")).Font("monospace").FontSize(11).TextColor(theme.SailInkFaint).SingleLine()
			ui.Text(c, i18n.T("overview.pulse.axis_now")).Font("monospace").FontSize(11).TextColor(theme.SailInkFaint).SingleLine()
		})
	})
}

func ovFormatPulseBucket(b apitypes.PulseBucket) string {
	slot := fmt.Sprintf("%s–%s", b.Start.Local().Format("15:04"), b.End.Local().Format("15:04"))
	if b.Total == 0 {
		return slot + i18n.T("overview.pulse.bucket_no_requests")
	}
	if b.Error > 0 {
		ok := b.Total - b.Error
		if ok < 0 {
			ok = 0
		}
		return fmt.Sprintf(i18n.T("overview.pulse.bucket_stats"), slot, b.Total, ok, b.Error)
	}
	return fmt.Sprintf(i18n.T("overview.pulse.bucket_all_ok"), slot, b.Total)
}
