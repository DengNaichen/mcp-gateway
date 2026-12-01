package reference

import (
	"slices"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNormalizePath(t *testing.T) {
	for _, p := range []string{"", "/a.md", "C:/docs/a.md", "a//b.md", "./a.md", "topic/../a.md", ".hidden/a.md", "topic/.a.md", "a\\b.md", "a\n.md", "a\xff.md", strings.Repeat("p/", 16) + "a.md", strings.Repeat("x", 510) + ".md", "a.sh", "a.md/"} {
		if _, err := NormalizePath(p); err == nil {
			t.Errorf("accepted invalid path %q", p)
		}
	}
	for _, p := range []string{"index.md", "topic/café.MARKDOWN", "目录/文 档.Md"} {
		if got, err := NormalizePath(p); err != nil || got != p {
			t.Errorf("NormalizePath(%q) = %q, %v", p, got, err)
		}
	}
}

func TestValidateSnapshot(t *testing.T) {
	files := []DocInput{
		{"topic/fallback.md", "paragraph"},
		{"index.md", "---\ntitle: 'Team''s reference' # comment\n---\n# Ignored"},
		{"README.md", "# Read me\n"},
	}
	docs, revision, err := ValidateSnapshot(files, nil)
	if err != nil {
		t.Fatal(err)
	}
	titles := []string{docs[0].Title, docs[1].Title, docs[2].Title}
	if !slices.Equal(titles, []string{"Read me", "Team's reference", "fallback"}) || len(revision) != 64 {
		t.Fatalf("titles = %v, revision = %q", titles, revision)
	}
	slices.Reverse(files)
	_, other, err := ValidateSnapshot(files, nil)
	if err != nil || other != revision {
		t.Fatalf("revision changed with input order: %q %v", other, err)
	}
	files[0].Content += "changed"
	_, other, err = ValidateSnapshot(files, nil)
	if err != nil || other == revision {
		t.Fatalf("revision did not change with the content: %q %v", other, err)
	}

	for _, content := range []string{
		"See [guide](task-runner-best-practices-guide.md).",
		"Configure disk-encryption-configuration-keys first.",
		"weighs_and_measures_of_the_system",
		"Use `highs_and_lows_tracking_value`",
	} {
		t.Run(content, func(t *testing.T) {
			if _, _, err := ValidateSnapshot([]DocInput{{"doc.md", content}}, nil); err != nil {
				t.Fatal(err)
			}
		})
	}

	known := "fixture-secret-value"
	token := "ghp_" + strings.Repeat("Z", 36)
	for _, tc := range []struct {
		name  string
		files []DocInput
		want  string
	}{
		{"known", []DocInput{{"nested/doc.md", "line one\n" + known}}, "nested/doc.md:2: secret detected (known_secret)"},
		{"pattern", []DocInput{{"nested/doc.md", "line one\n" + token}}, "nested/doc.md:2: secret detected (github_token)"},
		{"model", []DocInput{{"nested/doc.md", "Key: sk-ant-" + strings.Repeat("m", 24)}}, "nested/doc.md:1: secret detected (model_token)"},
		{"aws", []DocInput{{"nested/doc.md", "Key: AKIA" + strings.Repeat("X", 16)}}, "nested/doc.md:1: secret detected (aws_access_key)"},
		{"google", []DocInput{{"nested/doc.md", "Key: AIza" + strings.Repeat("a", 35)}}, "nested/doc.md:1: secret detected (google_api_key)"},
		{"slack", []DocInput{{"nested/doc.md", "Key: xoxb-" + strings.Repeat("b", 12)}}, "nested/doc.md:1: secret detected (slack_token)"},
		{"pem", []DocInput{{"nested/doc.md", "-----BEGIN PRIVATE KEY-----"}}, "nested/doc.md:1: secret detected (private_key)"},
		{"path", []DocInput{{token + ".md", "clean"}}, "[redacted path]:1: secret detected (github_token)"},
		{"invalid UTF-8", []DocInput{{"doc.md", "\xff"}}, "valid UTF-8"},
		{"duplicate", []DocInput{{"doc.md", "a"}, {"doc.md", "b"}}, "duplicate path"},
		{"oversize", []DocInput{{"doc.md", strings.Repeat("a", MaxDocBytes+1)}}, "1 MiB"},
		{"too many", make([]DocInput, MaxDocs+1), "2000 documents"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, rev, err := ValidateSnapshot(tc.files, []string{known})
			if err == nil || !strings.Contains(err.Error(), tc.want) || strings.Contains(err.Error(), known) ||
				strings.Contains(err.Error(), token) || got != nil || rev != "" {
				t.Fatalf("snapshot validation = %v, %q, %v", got, rev, err)
			}
		})
	}
}

func TestSnapshotTitleSkipsFrontmatterAndFences(t *testing.T) {
	for _, tc := range []struct{ content, want string }{
		{"---\n# YAML comment\ntags: docs\n---\n# Visible heading\n", "Visible heading"},
		{"```sh\n# install deps\n```\n# Shell guide\n", "Shell guide"},
		{"  ~~~~bash\n~~~\n# still code\n~~~~  \n# Tilde guide\n", "Tilde guide"},
		{"---\n# comment\n...\n~~~\n# code\n~~~\nBody only", "fallback"},
		{"---\n# A heading after a rule\n", "A heading after a rule"},
	} {
		docs, _, err := ValidateSnapshot([]DocInput{{"topic/fallback.md", tc.content}}, nil)
		if err != nil || len(docs) != 1 || docs[0].Title != tc.want {
			t.Errorf("content %q: docs=%+v, err=%v, want title %q", tc.content, docs, err, tc.want)
		}
	}
}

func TestEntryAndIndex(t *testing.T) {
	metas := []DocMeta{{RelPath: "topic/a b.md", Title: "Details"}, {RelPath: "README.md", Title: "About"}, {RelPath: "index.md", Title: "Index"}}
	if p, _ := EntryPath(metas); p != "index.md" {
		t.Fatal(p)
	}
	if p, _ := EntryPath(metas[:2]); p != "README.md" {
		t.Fatal(p)
	}
	if _, found := EntryPath(metas[:1]); found {
		t.Fatal("unexpected entry file")
	}
	index := RenderIndex(Pack{Name: "Examples"}, metas)
	if !strings.HasPrefix(index, "# Examples\n\n- [About]") || !strings.Contains(index, "[Details](<topic/a b.md>)") || metas[0].RelPath != "topic/a b.md" {
		t.Fatalf("generated index = %q, metadata = %v", index, metas)
	}
}

func TestRenderPackListDescription(t *testing.T) {
	got := RenderPackList([]PackSummary{
		{ID: "described", Name: "Guide", Description: strings.Repeat("界", 201), DocCount: 2},
		{ID: "plain", Name: "Plain", DocCount: 3},
	})
	want := "- **described** — Guide: " + strings.Repeat("界", 199) + "… (2 documents)\n- **plain** — Plain (3 documents)\n"
	if got != want {
		t.Fatalf("pack list = %q, want %q", got, want)
	}
}

func TestPage(t *testing.T) {
	for _, tc := range []struct {
		name, content, want        string
		offset, limit, total, next int
		truncated                  bool
	}{
		{"default", strings.Repeat("x\n", 401), strings.Repeat("x\n", 400), 0, 0, 401, 401, true},
		{"line cap", strings.Repeat("x\n", 2001), strings.Repeat("x\n", 2000), 1, 5000, 2001, 2001, true},
		{"byte cap", strings.Repeat("x", MaxPageBytes-1) + "\na\n", strings.Repeat("x", MaxPageBytes-1) + "\n", 1, 4, 2, 2, true},
		{"long line", strings.Repeat("雪", MaxPageBytes/3+2) + "\nnext", strings.Repeat("雪", MaxPageBytes/3), 1, 4, 2, 2, true},
		{"tail", "first\n\nlast", "\nlast", 2, 5, 3, 0, false},
		{"past end", "first\n", "", 2, 5, 1, 0, false},
		{"empty", "", "", 0, 0, 0, 0, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, total, next, truncated := Page(tc.content, tc.offset, tc.limit)
			if got != tc.want || total != tc.total || next != tc.next || truncated != tc.truncated || !utf8.ValidString(got) {
				t.Fatalf("page = (%d bytes, %d total, %d next, %t truncated)", len(got), total, next, truncated)
			}
		})
	}
}

func TestVisibilityMonotonicUnderScopeSigning(t *testing.T) {
	subsets := func(items ...string) [][]string {
		var sets [][]string
		for bits := range 1 << len(items) {
			var set []string
			for i, item := range items {
				if bits&(1<<i) != 0 {
					set = append(set, item)
				}
			}
			sets = append(sets, set)
		}
		return sets
	}
	for _, repos := range subsets("*", "R", "S") {
		for _, refs := range subsets("*", "pack", "other") {
			for _, shared := range []bool{false, true} {
				for _, enabled := range []bool{false, true} {
					pack := Pack{ID: "pack", Repos: repos, Enabled: enabled}
					if !Visible(pack, refs, shared, Scoped, "") {
						continue
					}
					for _, signed := range []string{"R", "S", "unbound"} {
						if !Visible(pack, refs, shared, Scoped, signed) {
							t.Fatalf("removing %s signature grants access: pack=%+v refs=%v shared=%t", signed, pack, refs, shared)
						}
					}
				}
			}
		}
	}
}
