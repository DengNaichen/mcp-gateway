package reference

import (
	"strings"
	"unicode/utf8"
)

const MaxPageBytes = 64 << 10

func PageBounds(offset, limit int) (int, int) {
	if limit <= 0 {
		limit = 400
	}
	return max(1, offset), min(limit, 2000)
}

// Page returns complete lines where possible. A line larger than the byte
// budget is clipped at a UTF-8 boundary on its own page, then pagination
// advances to the following line.
func Page(content string, offset, limit int) (text string, totalLines int, nextOffset int, truncated bool) {
	offset, limit = PageBounds(offset, limit)
	var page strings.Builder
	for line := range strings.SplitAfterSeq(content, "\n") {
		if line == "" {
			break
		}
		totalLines++
		if totalLines < offset || nextOffset != 0 {
			continue
		}
		if totalLines-offset >= limit || page.Len() > 0 && page.Len()+len(line) > MaxPageBytes {
			nextOffset = totalLines
			continue
		}
		if len(line) > MaxPageBytes {
			end := MaxPageBytes
			for !utf8.RuneStart(line[end]) {
				end--
			}
			page.WriteString(line[:end])
			truncated = true
			continue
		}
		if truncated {
			nextOffset = totalLines
			continue
		}
		page.WriteString(line)
	}
	return page.String(), totalLines, nextOffset, truncated || nextOffset != 0
}
