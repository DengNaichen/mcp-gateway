// Package uitext cleans tool and service descriptions for display. It is a
// pure standard-library leaf shared by the desktop UI and the terminal UI so
// both render the same one-line summary and structured detail.
package uitext

import (
	"regexp"
	"strings"
	"unicode"
)

var (
	descFenceRe      = regexp.MustCompile("(?s)```.*?```")
	descLinkRe       = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	descNumberedRe   = regexp.MustCompile(`^\d+[.)]\s+`)
	descInlineTailRe = regexp.MustCompile(`(?i)(?:^|\s+)(args|arguments|parameters|params|returns|return|examples?|参数|参数说明|输入参数|返回值?)\s*[:：].*$`)
	descParamLineRe  = regexp.MustCompile("^[-*•+]?\\s*`?([A-Za-z0-9_.-]+)`?(?:\\s*\\(([^)]*)\\))?\\s*[:：-]\\s*(.+)$")
	descSpaceRe      = regexp.MustCompile(`\s+`)
)

// ParamDoc is one parameter line extracted from an Args:/Parameters: block.
type ParamDoc struct {
	Name string
	Type string
	Desc string
}

// StructuredDescription is a parsed tool or service description for detail
// and inspector views.
type StructuredDescription struct {
	Lead       string
	Paragraphs []string
	Bullets    []string
	Params     []ParamDoc
	HasMoreRaw bool
}

func isDescSectionHeader(line string) (kind string, rest string) {
	trimmed := strings.TrimSpace(strings.TrimLeft(line, "#*>- "))
	trimmed = strings.Trim(trimmed, "*_")
	lower := strings.ToLower(trimmed)

	paramPrefixes := []string{
		"args:", "args：", "arguments:", "arguments：",
		"parameters:", "parameters：", "params:", "params：",
		"inputs:", "inputs：", "input:", "input：",
		"参数:", "参数：", "参数说明:", "参数说明：", "输入参数:", "输入参数：",
	}
	for _, p := range paramPrefixes {
		if strings.HasPrefix(lower, p) {
			return "params", strings.TrimSpace(trimmed[len(p):])
		}
	}

	otherPrefixes := []string{
		"returns:", "returns：", "return:", "return：",
		"outputs:", "outputs：", "output:", "output：",
		"example:", "example：", "examples:", "examples：",
		"usage:", "usage：", "raises:", "raises：",
		"返回:", "返回：", "返回值:", "返回值：", "示例:", "示例：",
	}
	for _, p := range otherPrefixes {
		if strings.HasPrefix(lower, p) {
			return "meta", strings.TrimSpace(trimmed[len(p):])
		}
	}
	return "", ""
}

func stripInlineMarkdown(s string) string {
	s = descLinkRe.ReplaceAllString(s, "$1")
	s = strings.ReplaceAll(s, "**", "")
	s = strings.ReplaceAll(s, "__", "")
	s = strings.ReplaceAll(s, "`", "")
	s = descSpaceRe.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func isIdentifierOnlyHeading(s string) bool {
	if s == "" || strings.ContainsAny(s, " \t") {
		return false
	}
	for _, r := range s {
		if !(unicode.IsLetter(r) || unicode.IsDigit(r) || r == '_' || r == '-' || r == '.' || r == '/') {
			return false
		}
		if r > 127 {
			return false
		}
	}
	return true
}

func extractFirstSentence(text string, maxRunes int) string {
	runes := []rune(strings.TrimSpace(text))
	if len(runes) == 0 {
		return ""
	}
	for i := 0; i < len(runes); i++ {
		r := runes[i]
		if r == '。' || r == '！' || r == '？' || r == '；' {
			if i >= 5 {
				if r == '；' {
					return strings.TrimSpace(string(runes[:i]))
				}
				return strings.TrimSpace(string(runes[:i+1]))
			}
		}
		if (r == '.' || r == '!' || r == '?') && i >= 6 {
			if i+1 == len(runes) {
				return strings.TrimSpace(string(runes[:i+1]))
			}
			if unicode.IsSpace(runes[i+1]) {
				// Avoid splitting version numbers (v1.0) or abbreviations (e.g., i.e.).
				prev := runes[i-1]
				if unicode.IsDigit(prev) {
					continue
				}
				tailLower := strings.ToLower(string(runes[max(0, i-3) : i+1]))
				if strings.HasSuffix(tailLower, "e.g.") || strings.HasSuffix(tailLower, "i.e.") {
					continue
				}
				return strings.TrimSpace(string(runes[:i+1]))
			}
		}
	}
	if maxRunes > 0 && len(runes) > maxRunes {
		return strings.TrimSpace(string(runes[:maxRunes])) + "…"
	}
	return strings.TrimSpace(string(runes))
}

// CleanDescriptionSummary extracts a crisp one-sentence core summary suitable for 1–2 line list rows.
func CleanDescriptionSummary(raw string) string {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	norm = strings.TrimSpace(norm)
	if norm == "" {
		return ""
	}

	norm = descFenceRe.ReplaceAllString(norm, "\n")
	lines := strings.Split(norm, "\n")

	var paraParts []string
	for idx, rawLine := range lines {
		line := strings.TrimSpace(rawLine)
		if line == "" || line == "---" || line == "===" || line == "***" {
			if len(paraParts) > 0 {
				break
			}
			continue
		}
		if kind, _ := isDescSectionHeader(line); kind != "" {
			break
		}

		isHeading := strings.HasPrefix(line, "#")
		cleanedLine := strings.TrimSpace(strings.TrimLeft(line, "#>"))
		if isHeading && isIdentifierOnlyHeading(cleanedLine) && idx+1 < len(lines) {
			continue
		}

		// Strip leading list markers if description starts directly with bullets.
		for _, prefix := range []string{"- ", "* ", "+ ", "• "} {
			if strings.HasPrefix(cleanedLine, prefix) {
				if len(paraParts) > 0 {
					goto doneLines
				}
				cleanedLine = strings.TrimSpace(strings.TrimPrefix(cleanedLine, prefix))
				break
			}
		}
		if loc := descNumberedRe.FindStringIndex(cleanedLine); loc != nil {
			if len(paraParts) > 0 {
				break
			}
			cleanedLine = strings.TrimSpace(cleanedLine[loc[1]:])
		}

		cleanedLine = descInlineTailRe.ReplaceAllString(cleanedLine, "")
		cleanedLine = stripInlineMarkdown(cleanedLine)
		if cleanedLine != "" {
			paraParts = append(paraParts, cleanedLine)
			// Stop after first complete heading line so heading + body don't run together without punctuation.
			if isHeading {
				break
			}
		}
	}
doneLines:
	joined := strings.Join(paraParts, " ")
	joined = descInlineTailRe.ReplaceAllString(joined, "")
	joined = stripInlineMarkdown(joined)
	return extractFirstSentence(joined, 140)
}

// ParseStructuredDescription splits a raw description into lead prose, bullets, and parameter blocks.
func ParseStructuredDescription(raw string) StructuredDescription {
	norm := strings.ReplaceAll(raw, "\r\n", "\n")
	norm = strings.ReplaceAll(norm, "\r", "\n")
	norm = strings.TrimSpace(norm)
	if norm == "" {
		return StructuredDescription{}
	}

	hasCodeFence := strings.Contains(norm, "```")
	lines := strings.Split(descFenceRe.ReplaceAllString(norm, "\n"), "\n")
	p := descParser{mode: "prose"}
	for idx, rawLine := range lines {
		p.feedLine(rawLine, idx, len(lines))
	}
	p.flushPara()
	p.finalize(norm, hasCodeFence)
	return p.out
}

type descParser struct {
	out     StructuredDescription
	mode    string // "prose", "params", "meta"
	curPara []string
}

func (p *descParser) flushPara() {
	if len(p.curPara) == 0 {
		return
	}
	para := strings.TrimSpace(strings.Join(p.curPara, " "))
	p.curPara = nil
	if para == "" {
		return
	}
	if p.out.Lead == "" {
		p.out.Lead = para
	} else {
		p.out.Paragraphs = append(p.out.Paragraphs, para)
	}
}

func (p *descParser) feedLine(rawLine string, idx, totalLines int) {
	trimmed := strings.TrimSpace(rawLine)
	if trimmed == "" || trimmed == "---" || trimmed == "===" {
		p.flushPara()
		return
	}
	if secKind, rest := isDescSectionHeader(trimmed); secKind != "" {
		p.handleSectionHeader(secKind, rest)
		return
	}
	if p.mode == "params" && p.handleParamsLine(rawLine, trimmed) {
		return
	}
	if p.mode == "meta" {
		if item := strings.TrimSpace(strings.TrimLeft(trimmed, "-*•+ ")); item != "" {
			p.out.Bullets = append(p.out.Bullets, item)
		}
		return
	}
	p.handleProseLine(trimmed, idx, totalLines)
}

func (p *descParser) handleSectionHeader(secKind, rest string) {
	p.flushPara()
	p.mode = secKind
	if rest == "" {
		return
	}
	if secKind == "params" {
		if item, ok := parseDescParamLine(rest); ok {
			p.out.Params = append(p.out.Params, item)
		}
		return
	}
	if secKind == "meta" {
		p.out.Bullets = append(p.out.Bullets, rest)
	}
}

func (p *descParser) handleParamsLine(rawLine, trimmed string) bool {
	if item, ok := parseDescParamLine(trimmed); ok {
		p.out.Params = append(p.out.Params, item)
		return true
	}
	isIndented := strings.HasPrefix(rawLine, "  ") || strings.HasPrefix(rawLine, "\t")
	if isIndented && len(p.out.Params) > 0 {
		last := &p.out.Params[len(p.out.Params)-1]
		last.Desc = strings.TrimSpace(last.Desc + " " + stripInlineMarkdown(trimmed))
		return true
	}
	p.mode = "prose"
	return false
}

func (p *descParser) handleProseLine(trimmed string, idx, totalLines int) {
	if strings.HasPrefix(trimmed, "#") {
		p.flushPara()
		h := strings.TrimSpace(strings.TrimLeft(trimmed, "#"))
		if isIdentifierOnlyHeading(h) && idx+1 < totalLines {
			return
		}
		if h != "" {
			p.curPara = append(p.curPara, h)
			p.flushPara()
		}
		return
	}
	if bulletBody, ok := parseDescBulletLine(trimmed); ok {
		p.flushPara()
		if bulletBody != "" {
			p.out.Bullets = append(p.out.Bullets, bulletBody)
		}
		return
	}
	if loc := descInlineTailRe.FindStringIndex(trimmed); loc != nil && loc[0] > 0 {
		if head := strings.TrimSpace(trimmed[:loc[0]]); head != "" {
			p.curPara = append(p.curPara, head)
		}
		p.flushPara()
		tail := strings.TrimSpace(trimmed[loc[0]:])
		if _, rest := isDescSectionHeader(tail); rest != "" {
			p.out.HasMoreRaw = true
		}
		return
	}
	p.curPara = append(p.curPara, descLinkRe.ReplaceAllString(trimmed, "$1"))
}

func (p *descParser) finalize(norm string, hasCodeFence bool) {
	if p.out.Lead == "" && len(p.out.Bullets) > 0 {
		p.out.Lead = p.out.Bullets[0]
		p.out.Bullets = p.out.Bullets[1:]
	}
	if hasCodeFence ||
		len(p.out.Paragraphs) > 1 ||
		len(p.out.Bullets) > 5 ||
		len(p.out.Params) > 0 ||
		(strings.Contains(norm, "\n") && len([]rune(norm)) > len([]rune(p.out.Lead))+20) {
		p.out.HasMoreRaw = true
	}
}

func parseDescParamLine(line string) (ParamDoc, bool) {
	m := descParamLineRe.FindStringSubmatch(line)
	if m == nil {
		return ParamDoc{}, false
	}
	return ParamDoc{
		Name: m[1],
		Type: strings.TrimSpace(m[2]),
		Desc: stripInlineMarkdown(m[3]),
	}, true
}

func parseDescBulletLine(trimmed string) (string, bool) {
	for _, pfx := range []string{"- ", "* ", "+ ", "• "} {
		if strings.HasPrefix(trimmed, pfx) {
			return strings.TrimSpace(strings.TrimPrefix(trimmed, pfx)), true
		}
	}
	if loc := descNumberedRe.FindStringIndex(trimmed); loc != nil {
		return strings.TrimSpace(trimmed[loc[1]:]), true
	}
	return "", false
}

// StripMarkdownLinks replaces Markdown links [text](url) with their text.
func StripMarkdownLinks(s string) string {
	return descLinkRe.ReplaceAllString(s, "$1")
}
