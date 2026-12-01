package uitext

import (
	"reflect"
	"strings"
	"testing"
)

func TestParseStructuredDescription(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want StructuredDescription
	}{
		{name: "empty", raw: "   \r\n ", want: StructuredDescription{}},
		{
			name: "identifierHeadingSkippedAndBulletsExtracted",
			raw:  "## search_issues\r\n\r\nSearch issues quickly.\r\n\r\n- Filter by label\r\n1. Supports pagination\r\n",
			want: StructuredDescription{Lead: "Search issues quickly.", Bullets: []string{"Filter by label", "Supports pagination"}, HasMoreRaw: true},
		},
		{
			name: "bulletsPromoteFirstToLeadWhenNoProse",
			raw:  "- First bullet\n- Second bullet",
			want: StructuredDescription{Lead: "First bullet", Bullets: []string{"Second bullet"}},
		},
		{
			name: "paramsWithIndentedContinuationAndMetaSection",
			raw:  "Run query.\n\nArgs:\n  sql (string): SQL query\n    with multiline detail\n\nReturns:\n- Read-only only\n",
			want: StructuredDescription{
				Lead:       "Run query.",
				Bullets:    []string{"Read-only only"},
				Params:     []ParamDoc{{Name: "sql", Type: "string", Desc: "SQL query with multiline detail"}},
				HasMoreRaw: true,
			},
		},
		{
			name: "inlineArgsTailAndCodeFence",
			raw:  "Fetch commits. Args: repo (string)\n```json\n{}\n```",
			want: StructuredDescription{Lead: "Fetch commits.", HasMoreRaw: true},
		},
		{
			name: "markdownLinkStrippedInProse",
			raw:  "See [docs](https://example.com) for details.",
			want: StructuredDescription{Lead: "See docs for details."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParseStructuredDescription(tt.raw); !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("ParseStructuredDescription() =\n%#v\nwant:\n%#v", got, tt.want)
			}
		})
	}
}

func TestCleanDescriptionSummary(t *testing.T) {
	tests := []struct{ name, raw, want string }{
		{"empty", "  \n", ""},
		{
			"cjkFirstSentenceAfterIdentifierHeading",
			"## search_issues\n\n搜索 GitHub Issues 与 Pull Requests，支持按状态和标签过滤。更多细节请参考上游文档。\n\n- 支持 `is:open`\n\nArgs:\n  query (string): 搜索关键词\n",
			"搜索 GitHub Issues 与 Pull Requests，支持按状态和标签过滤。",
		},
		{"inlineArgsTail", "Fetch repository commits from default branch. Args: owner (str), repo (str)", "Fetch repository commits from default branch."},
		{"versionNumberNotASentenceEnd", "Use API v1. 2 is next. Done", "Use API v1. 2 is next."},
		{"abbreviationKept", "Query e.g. issues by label. More text here.", "Query e.g. issues by label."},
		{"fenceAndMarkdownStripped", "```sh\nrm -rf /\n```\n**List** `repos` for [user](https://x.y).", "List repos for user."},
		{"leadingBulletStripped", "- Lists open pull requests\n- second", "Lists open pull requests"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := CleanDescriptionSummary(tt.raw); got != tt.want {
				t.Fatalf("CleanDescriptionSummary(%q) = %q, want %q", tt.raw, got, tt.want)
			}
		})
	}
}

func TestCleanDescriptionSummaryCapsUnpunctuatedText(t *testing.T) {
	got := CleanDescriptionSummary(strings.Repeat("word ", 60))
	if r := []rune(got); len(r) > 141 || r[len(r)-1] != '…' {
		t.Fatalf("summary not capped at 140 runes plus ellipsis: %d %q", len(r), got)
	}
}

func TestStripMarkdownLinks(t *testing.T) {
	if got := StripMarkdownLinks("see [a](b) and [c](d)"); got != "see a and c" {
		t.Fatalf("StripMarkdownLinks = %q", got)
	}
}
