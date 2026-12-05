package theme

import (
	"github.com/DengNaichen/mcp-gateway/internal/i18n"

	"github.com/egoist/mygo/ui"
)

// SailCard renders a spacious elevated surface card with single-layer border and light shadow.
func SailCard(c *ui.Context, fn func()) ui.Element {
	return ApplyCardElevation(
		ui.Column(c).
			FillWidth().
			Padding(20, 22).
			Gap(16).
			Radius(10).
			Background(SailBgSurface),
	).Children(fn)
}

// SailFlushCard renders a zero-padding card container for hairline-divided lists (no card-in-card borders).
func SailFlushCard(c *ui.Context, fn func()) ui.Element {
	return ApplyCardElevation(
		ui.Column(c).
			FillWidth().
			Radius(10).
			Background(SailBgSurface),
	).Clip().Children(fn)
}

// SailGroupHeader renders an in-list group label without a fill: groups are
// separated by a single hairline above the label plus whitespace. The row
// before a group header must not draw its own bottom divider (no double
// rules), and the label sits on its first row without a divider in between.
// The first group in a list (directly under a toolbar) omits the hairline.
func SailGroupHeader(c *ui.Context, label string, count int, padX float32, first bool) {
	row := ui.Row(c).FillWidth().Padding(16, padX, 6, padX).Gap(6).AlignItems(ui.Baseline)
	if first {
		row.Padding(14, padX, 6, padX)
	} else {
		row.BorderWidth(1, 0, 0, 0).BorderColor(SailDivider)
	}
	row.Children(func() {
		ui.Text(c, label).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted).SingleLine()
		ui.Textf(c, "%d", count).FontSize(11.5).FontFeatures("tnum").TextColor(SailInkFaint).SingleLine()
	})
}

// SailListCardHeader renders a clean header row at the top of a SailFlushCard.
func SailListCardHeader(c *ui.Context, title, note string, right func()) {
	ui.Row(c).
		FillWidth().
		Padding(16, 20).
		Gap(12).
		BorderWidth(0, 0, 1, 0).
		BorderColor(SailDivider).
		AlignItems(ui.Center).
		Justify(ui.SpaceBetween).
		Children(func() {
			ui.Row(c).Grow(1).MinWidth(0).Gap(10).AlignItems(ui.Baseline).Children(func() {
				ui.Text(c, title).FontSize(14.5).FontWeight(600).TextColor(SailInkStrong).SingleLine()
				if note != "" {
					ui.Text(c, note).FontSize(12).TextColor(SailInkMuted).SingleLine()
				}
			})
			if right != nil {
				ui.Row(c).Shrink(0).Gap(8).AlignItems(ui.Center).Children(right)
			}
		})
}

// SailSubtleCard renders a borderless soft inset surface so nested sections never stack double borders.
func SailSubtleCard(c *ui.Context, fn func()) ui.Element {
	return ui.Column(c).
		FillWidth().
		Padding(14, 16).
		Gap(10).
		Radius(8).
		Background(SailBgSubtle).
		Children(fn)
}

// SailCardTitle renders a consistent card header row with optional short note and right-aligned actions.
func SailCardTitle(c *ui.Context, title, subtitle string, right func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(12).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(15).FontWeight(600).TextColor(SailInkStrong)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12).TextColor(SailInkMuted)
			}
		})
		if right != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(right)
		}
	})
}

// SailSectionHeader renders a restrained top-of-page title and right-aligned primary actions.
func SailSectionHeader(c *ui.Context, title, subtitle string, right func()) {
	ui.Row(c).FillWidth().AlignItems(ui.Center).Justify(ui.SpaceBetween).Gap(16).Children(func() {
		ui.Column(c).Grow(1).MinWidth(0).Gap(3).Children(func() {
			ui.Text(c, title).FontSize(21).Bold().LetterSpacing(-0.2).TextColor(SailInkStrong)
			if subtitle != "" {
				ui.Text(c, subtitle).FontSize(12.5).TextColor(SailInkMuted)
			}
		})
		if right != nil {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(right)
		}
	})
}

// SailBadge renders a semantic pill badge. Reserve high-saturation tones for RW, warnings, or errors.
func SailBadge(c *ui.Context, label string, tone BadgeTone) ui.Element {
	tc := ColorsForTone(tone)
	return ui.Row(c).
		Padding(2, 7).
		Radius(999).
		Background(tc.Bg).
		Border(1, tc.Border).
		AlignItems(ui.Center).
		Gap(4).
		Children(func() {
			ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tc.Ink).SingleLine()
		})
}

// SailBadgeDot renders a semantic pill badge with a leading status dot.
func SailBadgeDot(c *ui.Context, label string, tone BadgeTone) ui.Element {
	tc := ColorsForTone(tone)
	return ui.Row(c).
		Padding(2, 8).
		Radius(999).
		Background(tc.Bg).
		Border(1, tc.Border).
		AlignItems(ui.Center).
		Gap(5).
		Children(func() {
			ui.Box(c).Size(6, 6).Radius(999).Background(tc.Ink)
			ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tc.Ink).SingleLine()
		})
}

// SailQuietStatus renders a low-noise dot + plain text indicator for normal healthy states (Badge Diet).
func SailQuietStatus(c *ui.Context, label string, dotColor, textColor ui.Color) ui.Element {
	return ui.Row(c).Gap(6).AlignItems(ui.Center).Shrink(0).Children(func() {
		ui.Box(c).Size(6, 6).Radius(999).Background(dotColor).Shrink(0)
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(textColor).SingleLine()
	})
}

// SailStatusDot renders a small circular status dot.
func SailStatusDot(c *ui.Context, color ui.Color) ui.Element {
	return ui.Box(c).Size(6.5, 6.5).Radius(999).Background(color).Shrink(0)
}

// SailEmptyState renders a calm centered placeholder with optional primary action.
func SailEmptyState(c *ui.Context, title, description, actionLabel string, onAction func()) {
	ui.Column(c).
		FillWidth().
		Padding(32, 24).
		Gap(8).
		Radius(8).
		Background(SailBgSubtle).
		AlignItems(ui.Center).
		Children(func() {
			ui.Text(c, title).FontSize(14).FontWeight(600).TextColor(SailInkStrong)
			if description != "" {
				ui.Text(c, description).FontSize(12.5).LineHeight(1.5).TextColor(SailInkMuted).TextAlign(ui.Center).MaxWidth(440)
			}
			if actionLabel != "" && onAction != nil {
				if SailPrimaryButton(c, actionLabel).Margin(6, 0, 0, 0).Clicked() {
					onAction()
				}
			}
		})
}

// SailKeyValueRow renders a two-column hairline metadata row.
func SailKeyValueRow(c *ui.Context, key, value string, mono bool) {
	ui.Row(c).FillWidth().Padding(6, 0).Gap(12).AlignItems(ui.Start).Children(func() {
		ui.Text(c, key).Width(116).Shrink(0).FontSize(12).FontWeight(500).TextColor(SailInkMuted)
		val := ui.Text(c, value).Grow(1).MinWidth(0).FontSize(12.5).LineHeight(1.45).TextColor(SailInkStrong).Selectable()
		if mono {
			val.Font("monospace").FontSize(12)
		}
	})
}

// SailCodeBlock renders a deep navy code/JSON viewer with a one-click copy button.
func SailCodeBlock(c *ui.Context, title, code string, onCopied func()) {
	ui.Column(c).
		FillWidth().
		Radius(8).
		Background(SailNavyBg).
		Border(1, SailNavyBorder).
		Clip().
		Children(func() {
			ui.Row(c).
				FillWidth().
				Padding(8, 12).
				Background(SailNavyHeader).
				BorderWidth(0, 0, 1, 0).
				BorderColor(SailNavyBorder).
				AlignItems(ui.Center).
				Justify(ui.SpaceBetween).
				Children(func() {
					label := title
					if label == "" {
						label = "JSON"
					}
					ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(SailNavyMuted).Font("monospace")
					copyBtn := ui.ButtonBase(c).
						Padding(3, 9).
						Radius(5).
						Background(SailNavyControl).
						Border(1, SailNavyBorder).
						Cursor(ui.CursorPointer)
					if copyBtn.Hovered() {
						copyBtn.Background(SailNavyControlHover)
					}
					copyBtn.Children(func() {
						ui.Text(c, i18n.T("common.copy")).FontSize(11).FontWeight(500).TextColor(SailNavyText).SingleLine()
					})
					if copyBtn.Clicked() {
						c.WriteClipboard(code)
						if onCopied != nil {
							onCopied()
						} else {
							c.Toast(i18n.T("theme.copied"))
						}
					}
				})
			ui.ScrollBoth(c).FillWidth().MaxHeight(300).Padding(12, 14).Children(func() {
				ui.Text(c, code).
					Font("monospace").
					FontSize(12).
					FixedLineHeight(18).
					TextColor(SailNavyText).
					Selectable().
					NoWrap()
			})
		})
}

// SailAlertBox renders a tinted semantic banner for errors, warnings, or status feedback.
func SailAlertBox(c *ui.Context, tone BadgeTone, title, detail string) {
	if title == "" && detail == "" {
		return
	}
	tc := ColorsForTone(tone)
	ui.Column(c).
		FillWidth().
		Padding(12, 14).
		Gap(4).
		Radius(8).
		Background(tc.Bg).
		Border(1, tc.Border).
		Children(func() {
			if title != "" {
				ui.Text(c, title).FontSize(12.5).FontWeight(600).TextColor(tc.Ink)
			}
			if detail != "" {
				ui.Text(c, detail).FontSize(12).LineHeight(1.45).TextColor(tc.Ink).Selectable()
			}
		})
}

const (
	// SailControlHeightMd is the standard 32px height for toolbars, search fields, form inputs, selects, segmented controls, and standard buttons.
	SailControlHeightMd float32 = 32
	// SailControlHeightSm is the compact 28px height for inline row actions, card header actions, and topbar chips.
	SailControlHeightSm float32 = 28
)

// SailButton keeps secondary actions lightly raised, with a flat pressed face.
func SailButton(c *ui.Context, label string) ui.Element {
	btn := ui.Button(c, label).
		Height(SailControlHeightMd).
		Padding(0, 12).
		FontSize(12.5).
		Background(SailBgControl).
		Border(1, SailSurfaceBorder)
	if btn.Pressed() {
		btn.Background(SailBgMuted)
	} else {
		ApplyControlElevation(btn, true)
		if btn.Hovered() {
			btn.Background(SailBgHover)
		}
	}
	return btn
}

// SailPrimaryButton preserves the native primary face and its interaction states.
func SailPrimaryButton(c *ui.Context, label string) ui.Element {
	btn := ui.PrimaryButton(c, label).
		Height(SailControlHeightMd).
		Padding(0, 12).
		FontSize(12.5)
	if !btn.Pressed() {
		ApplyControlElevation(btn, false)
	}
	return btn
}

// SailSmallButton renders a compact secondary action using the shared control surface.
func SailSmallButton(c *ui.Context, label string) ui.Element {
	return SailButton(c, label).Height(SailControlHeightSm).Padding(0, 10).FontSize(12)
}

// SailSmallPrimaryButton renders a compact primary action aligned to SailControlHeightSm.
func SailSmallPrimaryButton(c *ui.Context, label string) ui.Element {
	return SailPrimaryButton(c, label).Height(SailControlHeightSm).Padding(0, 10).FontSize(12)
}

// SailDangerButton renders a compact red-tinted action button for destructive or warning actions.
func SailDangerButton(c *ui.Context, label string) ui.Element {
	btn := ui.ButtonBase(c).
		Height(SailControlHeightSm).
		Padding(0, 10).
		Radius(6).
		Background(SailDangerBg).
		Border(1, SailDangerBorder).
		Cursor(ui.CursorPointer)
	if btn.Hovered() {
		btn.Background(SailDangerBorder)
	}
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(600).TextColor(SailDangerInk).SingleLine()
	})
	return btn
}

// SailTextInput creates a standard-height single-line text input aligned to SailControlHeightMd.
func SailTextInput(c *ui.Context, value *string) ui.Element {
	return ui.TextInput(c, value).Height(SailControlHeightMd).FontSize(12.5)
}

// SailSearchField creates a standard-height search field aligned to SailControlHeightMd.
func SailSearchField(c *ui.Context, query *string) ui.Element {
	return ui.SearchField(c, query).Height(SailControlHeightMd).FontSize(12.5)
}

// SailSegmented creates a standard-height segmented control aligned to SailControlHeightMd.
func SailSegmented(c *ui.Context, selected *int, labels ...string) ui.Element {
	return ui.Segmented(c, selected, labels...).Height(SailControlHeightMd)
}

// SailSelect creates a standard-height select trigger aligned to SailControlHeightMd.
func SailSelect(c *ui.Context, selected *string, options []string) ui.Element {
	return ui.Select(c, selected, options).Height(SailControlHeightMd).FontSize(12.5)
}
