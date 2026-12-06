package maintenance

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/jsonutil"
)

// readyRunWithoutSuite stores a validated draft of two new tools whose
// service has no acceptance suite, the state every desktop-only owner sees.
func readyRunWithoutSuite(t *testing.T, m *Maintainer) MaintenanceRun {
	t.Helper()
	r := enqueueTest(t, m, true)
	r.Status = "ready"
	r.Tools = []Tool{
		{ID: "service.logs", ServerID: "service", Name: "logs", Description: "Search logs", ReadOnly: true, InputSchema: objectSchema(map[string]any{}), Method: "GET", Path: "/logs"},
		{ID: "service.restart", ServerID: "service", Name: "restart", Description: "Restart a service", InputSchema: objectSchema(map[string]any{}), Method: "POST", Path: "/restart"},
	}
	r.Acceptance = AcceptanceReport{Results: []AcceptanceResult{}, MissingCoverage: []string{}, RoutingFingerprint: m.router.RoutingFingerprint("service")}
	r.Review = publicationReview(r.Before, r.Tools, true)
	revision := filepath.Join(m.directory(r.ID), "revision")
	if err := os.MkdirAll(revision, 0700); err != nil {
		t.Fatal(err)
	}
	content := []byte(`{"summary":"fixture","tools":[]}`)
	if err := os.WriteFile(filepath.Join(revision, "manifest.json"), content, 0400); err != nil {
		t.Fatal(err)
	}
	r.Artifacts = map[string]string{"manifest.json": jsonutil.MustDigest(string(content))}
	if err := m.saveRun(r); err != nil {
		t.Fatal(err)
	}
	return r
}

func toolByID(t *testing.T, tools []Tool, id string) Tool {
	t.Helper()
	for _, tool := range tools {
		if tool.ID == id {
			return tool
		}
	}
	t.Fatalf("tool %s missing", id)
	return Tool{}
}

func TestOwnerPublishesWithoutSuiteApplyingDecisions(t *testing.T) {
	m := testMaintainer(t)
	r := readyRunWithoutSuite(t, m)

	// Scheduled publication never applies without a suite.
	if err := m.publish(publishOptions{ID: r.ID, PublishedBy: "scheduler"}); !errors.Is(err, ErrConflict) {
		t.Fatalf("scheduler published without a suite: %v", err)
	}

	hidden, desc := false, "  Read recent service logs. Use it before restarting anything.  "
	if err := m.Publish(r.ID, map[string]ToolDecision{"service.ghost": {Enabled: &hidden}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("decision for an unknown tool accepted: %v", err)
	}
	empty := "   "
	if err := m.Publish(r.ID, map[string]ToolDecision{"service.logs": {Description: &empty}}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty description accepted: %v", err)
	}
	if len(serverTools(m.catalog.Snapshot(), "service")) != 0 {
		t.Fatal("rejected decisions changed the catalog")
	}

	if err := m.Publish(r.ID, map[string]ToolDecision{
		"service.logs":    {Description: &desc},
		"service.restart": {Enabled: &hidden},
	}); err != nil {
		t.Fatal(err)
	}
	tools := serverTools(m.catalog.Snapshot(), "service")
	logs, restart := toolByID(t, tools, "service.logs"), toolByID(t, tools, "service.restart")
	if !logs.Enabled || logs.Description != strings.TrimSpace(desc) {
		t.Fatalf("owner description or default enablement lost: %+v", logs)
	}
	if restart.Enabled {
		t.Fatal("owner kept a new write tool hidden but it was enabled")
	}
	published, _ := m.GetRun(r.ID)
	if published.Status != "published" || toolByID(t, published.Tools, "service.logs").Description != strings.TrimSpace(desc) {
		t.Fatalf("run does not record the published decisions: %+v", published)
	}

	// Rollback compares against the decided tools and restores the empty baseline.
	if err := m.Rollback(r.ID); err != nil {
		t.Fatal(err)
	}
	if len(serverTools(m.catalog.Snapshot(), "service")) != 0 {
		t.Fatal("rollback did not restore the baseline")
	}
}

func TestSuiteSavedAfterBuildBlocksUnreviewedDraft(t *testing.T) {
	m := testMaintainer(t)
	r := readyRunWithoutSuite(t, m)
	suite := AcceptanceSuite{ServerID: "service", Contracts: []ContractCase{}, Routing: []RoutingCase{{Name: "logs", Intent: "logs", Expected: []string{"service.logs"}}}}
	if err := m.SaveAcceptance(suite); err != nil {
		t.Fatal(err)
	}
	if err := m.Publish(r.ID, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("draft built without the new suite was published: %v", err)
	}
}

func TestDismissKeepsToolsAndSuppressesSameContent(t *testing.T) {
	m := testMaintainer(t)
	r := readyRunWithoutSuite(t, m)
	if err := m.Dismiss(r.ID); err != nil {
		t.Fatal(err)
	}
	dismissed, _ := m.GetRun(r.ID)
	if dismissed.Status != "dismissed" || dismissed.DismissedAt == nil || dismissed.DismissedBy == "" {
		t.Fatalf("dismissal not recorded: %+v", dismissed)
	}
	if len(serverTools(m.catalog.Snapshot(), "service")) != 0 {
		t.Fatal("dismissal changed the catalog")
	}
	if err := m.Dismiss(r.ID); !errors.Is(err, ErrConflict) {
		t.Fatalf("dismissed twice: %v", err)
	}
	if err := m.Publish(r.ID, nil); !errors.Is(err, ErrConflict) {
		t.Fatalf("dismissed run published: %v", err)
	}

	// The same source content against the same baseline is not offered again.
	next := MaintenanceRun{ID: "next", ServerID: "service", Fingerprint: dismissed.Fingerprint, Baseline: dismissed.Baseline}
	if !m.isUnchangedSinceLatest(&next) {
		t.Fatal("dismissed content would be offered again")
	}
	next.Fingerprint = "changed-upstream"
	if m.isUnchangedSinceLatest(&next) {
		t.Fatal("new upstream content was suppressed by an old dismissal")
	}
}

func TestGeneratedDescriptionChangeRequiresReview(t *testing.T) {
	before := Tool{ID: "service.logs", ReadOnly: true, Description: "Search logs", InputSchema: objectSchema(map[string]any{})}
	after := before
	after.Description = "Search recent logs; use before restarting."
	if publicationReview([]Tool{before}, []Tool{after}, false).Required {
		t.Fatal("upstream wording change required review")
	}
	review := publicationReview([]Tool{before}, []Tool{after}, true)
	if !review.Required || review.Reasons[0].Code != "generated_description_changed" {
		t.Fatalf("AI-written description published unread: %+v", review)
	}
}
