package api

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/policy"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/contractmock"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
)

func requestBootstrap(handler http.Handler, tags ...string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "http://localhost/api/bootstrap", nil)
	for _, tag := range tags {
		r.Header.Add("If-None-Match", tag)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w
}

func requireBootstrap304(t *testing.T, w *httptest.ResponseRecorder, tag string) {
	t.Helper()
	if w.Code != http.StatusNotModified || w.Body.Len() != 0 || w.Header().Get("ETag") != tag {
		t.Fatalf("conditional bootstrap: status=%d bytes=%d etag=%q, want 304, 0 bytes and %s", w.Code, w.Body.Len(), w.Header().Get("ETag"), tag)
	}
}

func bootstrapAt(f *gatewayFixture, now *time.Time) http.Handler {
	s := newServer(f.g, f.svcs)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s.bootstrap(w, r, *now)
	})
}

func TestBootstrapConditionalRequest(t *testing.T) {
	f := newGatewayFixture(t)
	first := requestBootstrap(f.handler)
	boot := decodeM1Response[apitypes.Bootstrap](t, first, http.StatusOK)
	tag := first.Header().Get("ETag")
	if len(boot.Registry.Tools) == 0 || len(boot.Pulse) != activity.PulseBucketCount || !strings.HasPrefix(tag, `"`) || first.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("unconditional bootstrap did not include the representation and its validator")
	}

	// Fix the clock for repeated reads, including weak/list/wildcard matching.
	now := time.Now()
	handler := bootstrapAt(f, &now)
	tag = requestBootstrap(handler).Header().Get("ETag")
	for _, tags := range [][]string{{tag}, {"W/" + tag}, {`"opaque,with,commas", W/` + tag}, {`"miss"`, tag}, {"*"}} {
		requireBootstrap304(t, requestBootstrap(handler, tags...), tag)
	}
	for _, invalid := range []string{`"miss"`, strings.Trim(tag, `"`), tag + "bogus"} {
		w := requestBootstrap(handler, invalid)
		if w.Code != http.StatusOK || w.Header().Get("ETag") != tag {
			t.Fatalf("mismatched validator %q: HTTP %d", invalid, w.Code)
		}
	}

	forbidden := httptest.NewRequest(http.MethodGet, "http://remote.example/api/bootstrap", nil)
	forbidden.Header.Set("If-None-Match", "*")
	w := httptest.NewRecorder()
	f.handler.ServeHTTP(w, forbidden)
	if w.Code != http.StatusForbidden {
		t.Fatalf("conditional request bypassed loopback check: HTTP %d", w.Code)
	}
}

func TestBootstrapInvalidatesOnStateChanges(t *testing.T) {
	t.Setenv("GATEWAY_ROUTING", "flat")
	const token = "BOOTSTRAP_TEST_TOKEN"
	t.Setenv(token, "")
	f := newApprovalFixture(t, false, "")
	ctx := t.Context()
	peer, _ := contractmock.OAuthMCP()
	t.Cleanup(peer.Close)
	existing, _ := f.svcs.Registry.ReadOnly().Server("svc")
	source := registry.Server{ID: "credentials", Name: "Credentials", Kind: "http", Enabled: true, Endpoint: existing.Endpoint,
		Headers: map[string]string{"Authorization": "Bearer ${" + token + "}"}}
	oauth := registry.Server{ID: "remote", Name: "Remote", Kind: "mcp", Enabled: true, OAuth: true, Endpoint: peer.URL + "/mcp"}
	if err := f.g.SaveServer(source); err != nil {
		t.Fatal(err)
	}
	if err := f.g.SaveServer(oauth); err != nil {
		t.Fatal(err)
	}
	ping := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		respond(w, 200, decisionFixture("no_match", 0.1))
	}))
	t.Cleanup(ping.Close)
	settings, _ := f.svcs.Model.Config()
	settings.BaseURL = ping.URL
	if err := f.g.SaveSettings(settings, "", false); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	handler := bootstrapAt(f, &now)
	prev := requestBootstrap(handler).Header().Get("ETag")
	var approvalID, repoID, ruleID, profileID string
	var oauthStart gateway.OAuthStartResult
	root := t.TempDir()
	for _, tc := range []struct {
		name   string
		mutate func() error
		verify func(apitypes.Bootstrap) bool
	}{
		{"catalog and tool defaults", func() error {
			return f.svcs.Registry.Update(func(r registry.Registry) (registry.Registry, error) {
				r.Tools[0].Defaults = &registry.ToolDefaults{Description: "replacement"}
				return r, nil
			})
		}, func(b apitypes.Bootstrap) bool { return len(b.ToolDefaults) != 0 }},
		{"activity", func() error {
			f.svcs.Activity.Record("test", "success", "bootstrap update", time.Now(), nil)
			return nil
		}, func(b apitypes.Bootstrap) bool { return b.Events[0].Title == "bootstrap update" }},
		{"latest agent", func() error {
			f.svcs.Activity.Record("agent", "success", "bootstrap agent", time.Now(), nil)
			return nil
		}, func(b apitypes.Bootstrap) bool {
			return b.Setup.AgentLastRequest != nil && b.Setup.AgentLastRequest.Title == "bootstrap agent"
		}},
		{"approval create", func() error {
			approvalID = requireChallenge(t, localApprovalRequest(f, "POST", "/api/invoke", changeBody), "approval_required")
			return nil
		}, func(b apitypes.Bootstrap) bool { return b.PendingApprovals == 1 && b.Approvals[0].ID == approvalID }},
		{"approval decide", func() error {
			decideLocal(t, f, approvalID, "approve")
			return nil
		}, func(b apitypes.Bootstrap) bool {
			return b.PendingApprovals == 0 && b.Approvals[0].Status == "approved"
		}},
		{"credentials saved", func() error { return f.g.SetServerCredentials(source.ID, map[string]string{token: "local-secret"}) },
			func(b apitypes.Bootstrap) bool {
				return b.Setup.SourceReadiness[source.ID].Credentials.Credentials[0].Saved
			}},
		{"source connection check", func() error {
			_, err := f.g.TestSource(ctx, source)
			return err
		}, func(b apitypes.Bootstrap) bool { return b.Setup.SourceChecks[source.ID].Status == "success" }},
		{"live environment overrides check fingerprint", func() error { t.Setenv(token, "other-local-secret"); return nil },
			func(b apitypes.Bootstrap) bool { return b.Setup.SourceChecks[source.ID].Stale }},
		{"OAuth start", func() error {
			var err error
			oauthStart, err = f.g.StartServerOAuth(ctx, oauth.ID)
			return err
		}, nil},
		{"OAuth complete", func() error {
			auth, err := url.Parse(oauthStart.AuthorizationURL)
			if err != nil {
				return err
			}
			return f.g.CompleteServerOAuth(ctx, oauth.ID, oauthStart.SessionID, gateway.OAuthCompleteInput{Code: "auth-code-xyz", State: auth.Query().Get("state")})
		}, func(b apitypes.Bootstrap) bool { return b.Setup.SourceReadiness[oauth.ID].Credentials.OAuth.Authorized }},
		{"OAuth clear", func() error { return f.g.ClearServerOAuth(oauth.ID) },
			func(b apitypes.Bootstrap) bool {
				return !b.Setup.SourceReadiness[oauth.ID].Credentials.OAuth.Authorized
			}},
		{"model connection check", func() error {
			settings, _ := f.svcs.Model.Config()
			_, err := f.g.PingModel(ctx, settings, "", "", false)
			return err
		}, func(b apitypes.Bootstrap) bool {
			return b.Setup.ModelCheck != nil && b.Setup.ModelCheck.Status == "success"
		}},
		{"model settings and key", func() error {
			settings, _ := f.svcs.Model.Config()
			settings.Model = "new-model"
			return f.g.SaveSettings(settings, "new-model-key", false)
		}, func(b apitypes.Bootstrap) bool { return b.Settings.Model == "new-model" && b.KeyConfigured }},
		{"model profile", func() error {
			settings, _ := f.svcs.Model.Config()
			profile, err := f.g.StoreModelProfile(model.ModelProfile{BaseURL: settings.BaseURL, Model: "other-profile", MaxTools: settings.MaxTools, TimeoutSeconds: settings.TimeoutSeconds}, "other-key", false)
			profileID = profile.ID
			return err
		}, func(b apitypes.Bootstrap) bool {
			for _, p := range b.Profiles {
				if p.ID == profileID {
					return true
				}
			}
			return false
		}},
		{"model profile delete", func() error { return f.g.DeleteModelProfile(profileID) }, nil},
		{"scope observation", func() error {
			w := signedM1Request(t, f, root, "GET", "/api/catalog/services", "catalog_services", nil)
			if w.Code != http.StatusOK {
				return fmt.Errorf("scope observation: HTTP %d: %s", w.Code, w.Body)
			}
			return nil
		}, func(b apitypes.Bootstrap) bool { return len(b.Scopes.Observed) == 1 }},
		{"scope repository", func() error {
			repo, err := f.svcs.Scope.SaveRepository(ctx, scope.SaveRepositoryRequest{Name: "Bootstrap", Path: root})
			repoID = repo.ID
			return err
		}, func(b apitypes.Bootstrap) bool {
			return b.Scopes.Repositories[0].ID == repoID && len(b.Scopes.Observed) == 0
		}},
		{"scope rule", func() error {
			_, err := f.svcs.Scope.SaveScopeRule(scope.ScopeRule{RepoKey: repoID, Grants: []scope.ServiceGrant{{ServerID: "svc", Access: "ro"}}})
			return err
		}, func(b apitypes.Bootstrap) bool { return len(b.Scopes.Rules) == 2 }},
		{"scope matrix", func() error {
			_, err := f.svcs.Scope.SetMatrixLayout(scope.ScopeMatrixLayout{HiddenServiceIDs: []string{"svc"}})
			return err
		}, func(b apitypes.Bootstrap) bool { return len(b.Scopes.Matrix.HiddenServiceIDs) == 1 }},
		{"scope mode", func() error { return f.svcs.Scope.SetScopeMode(true) },
			func(b apitypes.Bootstrap) bool { return b.Scopes.Enforce && b.Policies.Enforce }},
		{"policy rule", func() error {
			rule, err := f.g.SavePolicyRule(policy.Rule{Enabled: true, Effect: "deny", RepoKey: "*", ServiceID: "*", Access: "*"})
			ruleID = rule.ID
			return err
		}, func(b apitypes.Bootstrap) bool { return len(b.Policies.Rules) == 2 }},
		{"policy rule delete", func() error { return f.g.DeletePolicyRule(ruleID) },
			func(b apitypes.Bootstrap) bool { return len(b.Policies.Rules) == 1 }},
		{"skill save", func() error {
			_, err := f.g.SaveSkill(registry.Skill{ID: "reader", Enabled: true, AllowedRepos: []string{"*"}, AllowedServices: []string{"svc"}})
			return err
		}, func(b apitypes.Bootstrap) bool { return len(b.Skills) == 1 && b.Skills[0].ID == "reader" }},
		{"skill delete", func() error { return f.g.DeleteSkill("reader") },
			func(b apitypes.Bootstrap) bool { return len(b.Skills) == 0 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := tc.mutate(); err != nil {
				t.Fatal(err)
			}
			w := requestBootstrap(handler, prev)
			b := decodeM1Response[apitypes.Bootstrap](t, w, http.StatusOK)
			if tag := w.Header().Get("ETag"); tag == "" || tag == prev {
				t.Fatalf("validator %q did not change", tag)
			} else {
				prev = tag
			}
			if tc.verify != nil && !tc.verify(b) {
				t.Fatal("response did not contain the mutation")
			}
			requireBootstrap304(t, requestBootstrap(handler, prev), prev)
		})
	}
}

func TestBootstrapApprovalExpiryWithinPulseSlot(t *testing.T) {
	for _, status := range []string{"pending", "approved"} {
		t.Run(status, func(t *testing.T) {
			f := newApprovalFixture(t, false, "")
			id := requireChallenge(t, localApprovalRequest(f, "POST", "/api/invoke", changeBody), "approval_required")
			deadlineField := func(a apitypes.Approval) string { return a.PendingExpiresAt }
			if status == "approved" {
				decideLocal(t, f, id, "approve")
				deadlineField = func(a apitypes.Approval) string { return a.ExpiresAt }
			}
			now := time.Now()
			handler := bootstrapAt(f, &now)
			b := decodeM1Response[apitypes.Bootstrap](t, requestBootstrap(handler), 200)
			deadline, err := time.Parse(time.RFC3339Nano, deadlineField(b.Approvals[0]))
			if err != nil {
				t.Fatal(err)
			}
			now = deadline.Add(-time.Nanosecond)
			before := requestBootstrap(handler)
			tag := before.Header().Get("ETag")
			base := decodeM1Response[apitypes.Bootstrap](t, before, 200)
			requireBootstrap304(t, requestBootstrap(handler, tag), tag)
			now = deadline
			after := requestBootstrap(handler, tag)
			next := decodeM1Response[apitypes.Bootstrap](t, after, 200)
			if next.Approvals[0].Status != "expired" || next.PendingApprovals != 0 || after.Header().Get("ETag") == tag || !reflect.DeepEqual(base.Pulse, next.Pulse) {
				t.Fatal("approval deadline did not invalidate independently of the pulse")
			}
		})
	}
}

func TestBootstrapPulseRolloverWithoutActivity(t *testing.T) {
	f := newGatewayFixture(t)
	now := activity.PulseSlot(time.Now()).Add(-time.Nanosecond)
	handler := bootstrapAt(f, &now)
	first := requestBootstrap(handler)
	tag := first.Header().Get("ETag")
	before := decodeM1Response[apitypes.Bootstrap](t, first, 200)
	requireBootstrap304(t, requestBootstrap(handler, tag), tag)
	now = now.Add(time.Nanosecond)
	w := requestBootstrap(handler, tag)
	after := decodeM1Response[apitypes.Bootstrap](t, w, 200)
	last := len(after.Pulse) - 1
	if !after.Pulse[last].Start.Equal(now) || before.Pulse[last].Start.Equal(after.Pulse[last].Start) || !reflect.DeepEqual(before.Events, after.Events) || w.Header().Get("ETag") == tag {
		t.Fatal("pulse rollover did not change the validator independently of event writes")
	}
}

func BenchmarkBootstrap(b *testing.B) {
	g, svcs, err := gateway.New(b.TempDir(), "http://localhost")
	if err != nil {
		b.Fatal(err)
	}
	b.Cleanup(func() { _ = g.Close() })
	const tools = 655
	schema := map[string]any{"type": "object", "properties": map[string]any{
		"query": map[string]any{"type": "string", "description": strings.Repeat("Detailed upstream documentation. ", 100)},
	}}
	if err := svcs.Registry.Update(func(_ registry.Registry) (registry.Registry, error) {
		r := registry.Registry{Servers: []registry.Server{{ID: "bench", Name: "Bench", Kind: "http", Endpoint: "http://localhost", Enabled: true}}}
		for i := range tools {
			id := fmt.Sprintf("bench.tool-%d", i)
			r.Tools = append(r.Tools, registry.Tool{ID: id, ServerID: "bench", Name: id, Enabled: true, Description: "Benchmark tool", InputSchema: schema,
				Defaults: &registry.ToolDefaults{Description: "Upstream description", ReadOnly: true}})
		}
		return r, nil
	}); err != nil {
		b.Fatal(err)
	}
	for range 100 {
		svcs.Activity.Record("invoke", "success", "bench.tool-0", time.Now(), map[string]string{"detail": strings.Repeat("x", 1024)})
	}
	s := newServer(g, svcs)
	now := time.Now()
	handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { s.bootstrap(w, r, now) })
	first := requestBootstrap(handler)
	tag := first.Header().Get("ETag")
	if first.Code != 200 || tag == "" || first.Body.Len() < 2<<20 {
		b.Fatalf("setup bootstrap: HTTP %d, %d bytes", first.Code, first.Body.Len())
	}
	for _, status := range []int{http.StatusOK, http.StatusNotModified} {
		b.Run(fmt.Sprint(status), func(b *testing.B) {
			var tags []string
			bytes := first.Body.Len()
			if status == http.StatusNotModified {
				tags = []string{tag}
				bytes = 0
			}
			b.ReportAllocs()
			for b.Loop() {
				w := requestBootstrap(handler, tags...)
				if w.Code != status || w.Body.Len() != bytes {
					b.Fatalf("HTTP %d, %d bytes; want %d, %d bytes", w.Code, w.Body.Len(), status, bytes)
				}
			}
			b.ReportMetric(float64(bytes), "body-B/op")
		})
	}
}
