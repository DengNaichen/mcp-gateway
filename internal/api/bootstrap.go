package api

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
	"github.com/DengNaichen/mcp-gateway/internal/jsonutil"
)

func (g *server) registerBootstrap(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/health", func(w http.ResponseWriter, r *http.Request) {
		build := buildinfo.Current()
		respond(w, 200, apitypes.Health{Status: "ok", Version: build.Version, Channel: build.Channel, Application: build.Identifier, InstanceID: g.instanceID, DataIdentity: buildinfo.DataIdentity(g.dataDir)})
	})
	mux.HandleFunc("GET /api/bootstrap", func(w http.ResponseWriter, r *http.Request) {
		g.bootstrap(w, r, time.Now())
	})
}

func (g *server) bootstrap(w http.ResponseWriter, r *http.Request, now time.Time) {
	catalog, catalogRev := g.registry.ReadOnlyVersion()
	setup, checkRev, err := g.gw.SetupForCatalog(catalog)
	if err != nil {
		fail(w, err)
		return
	}
	rows, pending, approvalRev, err := g.gw.BootstrapApprovals(now)
	if err != nil {
		fail(w, err)
		return
	}
	skills, err := g.gw.Skills()
	if err != nil {
		fail(w, err)
		return
	}
	settings, key := g.model.Config()
	boot := apitypes.Bootstrap{
		Skills:                mapSlice(skills, wireSkill),
		PendingApprovals:      pending,
		ApprovalRevision:      g.instanceID + ":" + strconv.FormatUint(approvalRev, 10),
		Settings:              apitypes.Settings(settings),
		KeyConfigured:         key,
		CredentialsPersistent: g.credentialsPersistent,
		Profiles:              mapSlice(g.model.ModelProfiles(), wireProfile),
		MCPURL:                g.baseURL + "/mcp",
		Setup:                 wireSetup(setup),
		Scopes:                wireScopeOverview(g.scope.ScopeOverview()),
		Policies:              wirePolicyOverview(g.gw.PolicyOverview()),
	}

	// Hash the projected fields, including live OAuth/credential readiness
	// and scope observations. The larger fields are covered by the revisions
	// of their snapshots and the exact Pulse window used for the response.
	input := struct {
		Instance                             string
		Catalog, Activity, Approvals, Checks uint64
		PulseSlot                            time.Time
		Fields                               *apitypes.Bootstrap
	}{g.instanceID, catalogRev, g.activity.Revision(), approvalRev, checkRev, activity.PulseSlot(now), &boot}
	sum, err := jsonutil.Digest(input)
	if err != nil {
		fail(w, err)
		return
	}
	tag := `"` + sum + `"`
	noStore(w)
	if matchesIfNoneMatch(r.Header.Values("If-None-Match"), tag) {
		w.Header().Set("ETag", tag)
		w.WriteHeader(http.StatusNotModified)
		return
	}

	events, pulse, activityRev := g.activity.Timeline(now)
	if activityRev != input.Activity {
		// A concurrent event arrived during the conditional check. Use the
		// revision paired with the actual events and buckets we will send.
		input.Activity = activityRev
		sum, err = jsonutil.Digest(input)
		if err != nil {
			fail(w, err)
			return
		}
		tag = `"` + sum + `"`
	}
	w.Header().Set("ETag", tag)
	respond(w, 200, completeBootstrap(boot, catalog.View(), rows, events, pulse))
}

func completeBootstrap(boot apitypes.Bootstrap, reg registry.Registry, rows []gateway.Approval, events []activity.Event, pulse []activity.PulseBucket) apitypes.Bootstrap {
	boot.Registry = wireRegistry(reg)
	boot.ToolDefaults = make(map[string]apitypes.ToolDefaults)
	for _, tool := range reg.Tools {
		if tool.Defaults != nil {
			boot.ToolDefaults[tool.ID] = apitypes.ToolDefaults(*tool.Defaults)
		}
	}
	boot.Approvals = mapSlice(rows, wireApproval)
	boot.Events = mapSlice(events, wireEvent)
	boot.Pulse = mapSlice(pulse, wirePulseBucket)
	return boot
}

// If-None-Match uses weak comparison. Scan quoted tags so commas inside
// opaque values are kept intact.
func matchesIfNoneMatch(values []string, tag string) bool {
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "*" {
			return true
		}
		for value != "" {
			value = strings.TrimLeft(value, " \t,")
			opaque := strings.TrimPrefix(value, "W/")
			if !strings.HasPrefix(opaque, `"`) {
				break
			}
			end := strings.IndexByte(opaque[1:], '"')
			if end < 0 {
				break
			}
			candidate := opaque[:end+2]
			value = strings.TrimLeft(opaque[end+2:], " \t")
			if value != "" && value[0] != ',' {
				break
			}
			if candidate == tag {
				return true
			}
		}
	}
	return false
}
