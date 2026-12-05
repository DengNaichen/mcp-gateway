package theme

import (
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/i18n"
	"github.com/DengNaichen/mcp-gateway/internal/uitext"

	"github.com/egoist/mygo/ui"
)

// SailDescSummary renders a cleaned secondary summary in list rows without blowing up row height.
func SailDescSummary(c *ui.Context, raw, emptyFallback string, maxLines int) ui.Element {
	summary := uitext.CleanDescriptionSummary(raw)
	if summary == "" {
		if emptyFallback == "" {
			return ui.Element{}
		}
		return ui.Text(c, emptyFallback).
			FontSize(12).
			TextColor(SailInkFaint).
			SingleLine()
	}
	t := ui.Text(c, summary).
		FontSize(12.5).
		LineHeight(1.42).
		TextColor(SailInkMuted)
	if maxLines <= 1 {
		t.SingleLine()
	} else {
		t.MaxLines(maxLines)
	}
	return t
}

// buildInlineSpans converts inline `code` and **bold** markers into crisp RichText spans.
func buildInlineSpans(text string, baseSize float32) []ui.Span {
	text = uitext.StripMarkdownLinks(text)
	var spans []ui.Span
	rem := text
	for len(rem) > 0 {
		tickIdx := strings.IndexByte(rem, '`')
		boldIdx := strings.Index(rem, "**")

		if tickIdx == -1 && boldIdx == -1 {
			spans = append(spans, ui.Span{Text: rem})
			break
		}

		if tickIdx != -1 && (boldIdx == -1 || tickIdx < boldIdx) {
			end := strings.IndexByte(rem[tickIdx+1:], '`')
			if end > 0 {
				if tickIdx > 0 {
					spans = append(spans, ui.Span{Text: rem[:tickIdx]})
				}
				codeStr := rem[tickIdx+1 : tickIdx+1+end]
				spans = append(spans, ui.Span{
					Text:       codeStr,
					Font:       "monospace",
					Size:       baseSize - 1,
					Color:      SailInkStrong,
					Background: SailBgMuted,
					Radius:     4,
					PaddingX:   4,
					PaddingY:   1,
				})
				rem = rem[tickIdx+1+end+1:]
				continue
			}
		}

		if boldIdx != -1 {
			end := strings.Index(rem[boldIdx+2:], "**")
			if end > 0 {
				if boldIdx > 0 {
					spans = append(spans, ui.Span{Text: rem[:boldIdx]})
				}
				boldStr := rem[boldIdx+2 : boldIdx+2+end]
				spans = append(spans, ui.Span{
					Text:   boldStr,
					Weight: 600,
					Color:  SailInkStrong,
				})
				rem = rem[boldIdx+2+end+2:]
				continue
			}
		}

		// Unmatched delimiter: emit as plain text.
		spans = append(spans, ui.Span{Text: rem})
		break
	}
	return spans
}

func renderInlineRichText(c *ui.Context, text string, fontSize, lineHeight float32, color ui.Color) ui.Element {
	spans := buildInlineSpans(text, fontSize)
	return ui.RichText(c, spans...).
		FontSize(fontSize).
		LineHeight(lineHeight).
		TextColor(color).
		Pretty().
		Selectable()
}

// SailDescriptionDetail renders a structured, high-readability description block for detail/inspector views.
func SailDescriptionDetail(c *ui.Context, key, raw string) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		ui.Text(c, i18n.T("theme.no_description")).FontSize(12.5).TextColor(SailInkFaint)
		return
	}

	parsed := uitext.ParseStructuredDescription(trimmed)
	col := ui.Column(c.Key(key)).FillWidth().Gap(10)
	rawOpen := ui.Local(col, "raw-open", func() bool { return false })

	col.Children(func() {
		if parsed.Lead != "" {
			renderInlineRichText(c, parsed.Lead, 13, 1.55, SailInkStrong)
		}

		maxParas := min(len(parsed.Paragraphs), 2)
		for i := 0; i < maxParas; i++ {
			renderInlineRichText(c, parsed.Paragraphs[i], 12.5, 1.55, SailInkBody)
		}

		if len(parsed.Bullets) > 0 {
			maxBullets := min(len(parsed.Bullets), 6)
			ui.Column(c).FillWidth().Gap(6).Padding(2, 0).Children(func() {
				for i := 0; i < maxBullets; i++ {
					item := parsed.Bullets[i]
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
						ui.Box(c).Size(4.5, 4.5).Radius(999).Background(SailInkFaint).Margin(7, 0, 0, 2).Shrink(0)
						renderInlineRichText(c, item, 12.5, 1.5, SailInkBody).Grow(1).MinWidth(0)
					})
				}
			})
		}

		if len(parsed.Params) > 0 {
			maxParams := min(len(parsed.Params), 6)
			ui.Column(c).FillWidth().Padding(10, 12).Gap(6).Radius(8).Background(SailBgSubtle).Children(func() {
				ui.Text(c, i18n.T("theme.parameters")).FontSize(11.5).FontWeight(600).TextColor(SailInkMuted)
				for i := 0; i < maxParams; i++ {
					p := parsed.Params[i]
					ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Start).Children(func() {
						label := p.Name
						if p.Type != "" {
							label += " (" + p.Type + ")"
						}
						ui.Text(c, label).Font("monospace").FontSize(11.5).FontWeight(600).TextColor(SailInkStrong).Shrink(0)
						ui.Text(c, p.Desc).Grow(1).MinWidth(0).FontSize(12).LineHeight(1.45).TextColor(SailInkMuted).Selectable()
					})
				}
			})
		}

		if parsed.HasMoreRaw {
			toggleBtn := ui.ButtonBase(c.Key("toggle-raw")).
				Padding(3, 6).
				Margin(0, 0, 0, -6).
				Radius(5).
				Gap(5).
				AlignItems(ui.Center).
				AlignSelf(ui.Start).
				Cursor(ui.CursorPointer)
			if toggleBtn.Hovered() {
				toggleBtn.Background(SailBgHover)
			}
			toggleBtn.Children(func() {
				rot := float32(0)
				lbl := i18n.T("theme.expand_raw")
				if *rawOpen {
					rot = 90
					lbl = i18n.T("theme.collapse_raw")
				}
				ui.Icon(c, IconChevronRight).Size(12, 12).TextColor(SailInkMuted).Rotate(rot)
				ui.Text(c, lbl).FontSize(12).FontWeight(500).TextColor(SailInkMuted).SingleLine()
			})
			if toggleBtn.Clicked() {
				*rawOpen = !*rawOpen
			}

			if *rawOpen {
				ui.Scroll(c.Key("raw-scroll")).
					FillWidth().
					MaxHeight(200).
					Padding(10, 12).
					Radius(6).
					Background(SailBgSubtle).
					Border(1, SailDivider).
					Children(func() {
						ui.Text(c, trimmed).
							Font("monospace").
							FontSize(11.5).
							LineHeight(1.5).
							TextColor(SailInkBody).
							Selectable()
					})
			}
		}
	})
}
