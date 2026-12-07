package routing

import (
	_ "embed"
	"encoding/json"
	"slices"
	"testing"
)

// GitHub MCP catalog subset from the reported calls, without a toolset that
// exposes GitHub Actions. Schema descriptions are omitted from this fixture.
//
//go:embed testdata/github-local.json
var githubLocalCatalog []byte

func TestLocalGitHubDiscovery(t *testing.T) {
	var tools []Tool
	if err := json.Unmarshal(githubLocalCatalog, &tools); err != nil {
		t.Fatal(err)
	}
	idx := NewBM25Index(tools)
	for _, tc := range []struct {
		intent string
		want   []string
	}{
		{"get pull request details, files, reviews, comments, and diff", []string{"github.pull_request_read"}},
		{"list issues and create issue in GitHub repository", []string{"github.list_issues", "github.issue_write"}},
		{"list GitHub Actions workflow runs", nil},
		{"get github actions job logs", nil},
	} {
		t.Run(tc.intent, func(t *testing.T) {
			result, err := idx.Discover(t.Context(), nil, Request{Intent: tc.intent, Services: []string{"github"}}, nil, tools, 4, Options{Local: true})
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, selection := range result.Tools {
				got = append(got, selection.ID)
			}
			if len(tc.want) == 0 && (result.Status != "no_match" || len(got) != 0) {
				t.Fatalf("expected no_match, got %s %v", result.Status, got)
			}
			for _, id := range tc.want {
				if result.Status != "selected" || len(got) > 4 || !slices.Contains(got, id) {
					t.Errorf("missing %s in %s %v", id, result.Status, got)
				}
			}
		})
	}
}
