package gateway

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"os"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/DengNaichen/mcp-gateway/core"
	"github.com/DengNaichen/mcp-gateway/core/fault"
	"github.com/DengNaichen/mcp-gateway/core/registry"
	"github.com/DengNaichen/mcp-gateway/core/request"
	"github.com/DengNaichen/mcp-gateway/core/routing"
	"github.com/DengNaichen/mcp-gateway/core/tooltrace"
	"github.com/DengNaichen/mcp-gateway/internal/access"
	"github.com/DengNaichen/mcp-gateway/internal/activity"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
	"github.com/DengNaichen/mcp-gateway/internal/catalog"
	"github.com/DengNaichen/mcp-gateway/internal/demo"
	"github.com/DengNaichen/mcp-gateway/internal/governance"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox"
	"github.com/DengNaichen/mcp-gateway/internal/market"
	"github.com/DengNaichen/mcp-gateway/internal/model"
	"github.com/DengNaichen/mcp-gateway/internal/remote"
	"github.com/DengNaichen/mcp-gateway/internal/scope"
	"github.com/DengNaichen/mcp-gateway/internal/secrets"
	"github.com/DengNaichen/mcp-gateway/internal/store"
	"github.com/DengNaichen/mcp-gateway/internal/upstream"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

type Gateway struct {
	Runtime    *core.Runtime
	market     *market.Service
	instanceID string
	// publicationConfigMu orders configuration mutations with approval retries
	// and final maintenance publication. Domains own their state locks.
	publicationConfigMu sync.RWMutex
	registry            *catalog.Service
	model               *model.Service
	credentials         *secrets.Store
	activity            *activity.Service
	checks              connectionChecks
	readiness           readinessCache
	auditRedactors      remote.AuditRedactorCache
	tracer              *tooltrace.Recorder
	dir                 string
	baseURL             string
	db                  *sql.DB
	storage             *store.Store
	configAudit         store.ConfigAudit
	upstream            *upstream.Service
	execution           sandbox.Policy
	routing             routing.Options
	maintenance         *maintenance.Maintainer
	scope               *scope.Service
	governance          *governance.Service
	stopToolSync        func()
}

type Options struct {
	OpenBrowser        func(string) error
	PersistCredentials bool
	CredentialBackend  secrets.Backend
}

func New(dir, baseURL string) (*Gateway, Services, error) {
	return NewWithOptions(dir, baseURL, Options{})
}
func NewWithOptions(dir, baseURL string, opts Options) (*Gateway, Services, error) {
	execution, err := sandbox.LoadPolicy()
	if err != nil {
		return nil, Services{}, err
	}
	u, err := url.Parse(baseURL)
	if err != nil || !access.LoopbackHost(u.Hostname()) {
		return nil, Services{}, invalid("仅支持本机回环地址监听")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, Services{}, fmt.Errorf("create data directory: %w", err)
	}
	storage, err := store.Open(dir)
	if err != nil {
		return nil, Services{}, err
	}
	ready := false
	defer func() {
		if !ready {
			if err := storage.Close(); err != nil {
				slog.Warn("close database after initialization failure", "error", err)
			}
		}
	}()
	scopeKey, err := workspace.EnsureScopeKey(dir)
	if err != nil {
		return nil, Services{}, fmt.Errorf("initialize scope key: %w", err)
	}
	db := storage.DB
	g := &Gateway{
		instanceID: uuid.NewString(),
		execution:  execution,
		dir:        dir,
		baseURL:    baseURL,
		db:         db,
		storage:    storage,
	}
	g.credentials, err = openCredentialStore(dir, opts)
	if err != nil {
		return nil, Services{}, err
	}
	g.upstream = upstream.New(upstream.Config{LookupEnv: g.lookupServerEnv, LookupSecret: g.lookupServerSecretOnly, OpenBrowser: opts.OpenBrowser, LoadOAuth: g.credentials.Get, SaveOAuth: g.saveOAuthCredential, BeforeOAuthStart: func(id string) error {
		return g.configAudit.Run(g.db, nil, []store.ConfigChange{oauthChange(id, "create", "login")}, nil)
	}})
	if err := g.loadRegistry(); err != nil {
		return nil, Services{}, err
	}
	count, err := store.Settings[model.Settings](db).Count()
	if err != nil {
		return nil, Services{}, fmt.Errorf("read settings count: %w", err)
	}
	if count == 0 {
		if err := g.registry.Update(func(registry.Registry) (registry.Registry, error) { return demo.Registry(baseURL), nil }); err != nil {
			return nil, Services{}, err
		}
	}
	// Relocate built-in demo endpoints when the listening port changes.
	g.configAudit = store.ConfigAudit{Prepare: g.prepareConfigAudit, Publish: func(row store.ActivityRow) { g.activity.Publish(row) }}
	g.registry = catalog.New(relocateDemoEndpoints(g.registry.Snapshot(), baseURL), func(r registry.Registry) error { return g.persistRegistry(r, nil) })
	g.scope, err = scope.New(scope.Options{
		ConfigAudit: g.configAudit, DB: db, Dir: dir, BaseURL: baseURL, Key: scopeKey,
		Clock: time.Now, Snapshot: g.registry.Snapshot,
		AdminCaller: func(context.Context) bool { return true },
	})
	if err != nil {
		return nil, Services{}, err
	}
	g.governance, err = governance.New(governance.Options{
		Storage: storage, ConfigAudit: g.configAudit,
		HasRepository: g.scope.HasRepository, Snapshot: g.registry.Snapshot,
		RedactAuditDetail: g.redactActivityDetail,
		RecordAudit: func(kind, status, title string, started time.Time, meta request.AuditMeta, detail any) {
			g.activity.RecordAudit(kind, status, title, started, meta, detail)
		},
	})
	if err != nil {
		return nil, Services{}, err
	}
	g.model, err = model.NewWithAudit(db, g.credentials, g.configAudit)
	if err != nil {
		return nil, Services{}, err
	}
	if err := g.loadEvents(); err != nil {
		return nil, Services{}, err
	}

	if g.routing, err = loadRoutingOptions(); err != nil {
		return nil, Services{}, err
	}
	g.maintenance, err = newMaintainer(g)
	if err != nil {
		return nil, Services{}, err
	}
	g.market = market.New(market.Options{Dir: dir, Snapshot: g.registry.Snapshot, ImportMCP: g.ImportMCP, SaveCredentials: g.saveServerCredentials, ErrorDetail: g.ErrorDetail})
	g.tracer = newLocalTracer(g.instanceID, dir)
	g.Runtime, err = core.New(g.runtimeOptions())
	if err != nil {
		return nil, Services{}, err
	}
	g.stopToolSync = g.startPeriodicToolSync()
	ready = true
	return g, g.services(), nil
}

func openCredentialStore(dir string, opts Options) (*secrets.Store, error) {
	backend := opts.CredentialBackend
	mode := os.Getenv("GATEWAY_CREDENTIAL_STORE")
	switch mode {
	case "":
		if opts.PersistCredentials {
			switch runtime.GOOS {
			case "darwin":
				mode = "keychain"
			case "windows":
				mode = "dpapi"
			}
		}
	case "memory", "keychain", "dpapi":
	default:
		return nil, invalid("GATEWAY_CREDENTIAL_STORE 必须为 memory、keychain 或 dpapi")
	}
	if backend == nil {
		var err error
		switch mode {
		case "keychain":
			backend, err = secrets.Keychain(buildinfo.Current().Channel, dir)
		case "dpapi":
			backend, err = secrets.DPAPI(buildinfo.Current().Channel, dir)
		}
		if err != nil {
			return nil, err
		}
	}
	return secrets.Open(backend)
}

func relocateDemoEndpoints(reg registry.Registry, baseURL string) registry.Registry {
	for i := range reg.Servers {
		if reg.Servers[i].Demo {
			switch reg.Servers[i].Kind {
			case "mcp":
				reg.Servers[i].Endpoint = baseURL + "/demo/mcp"
			case "http":
				reg.Servers[i].Endpoint = baseURL + "/demo/api"
			}
		}
	}
	return reg
}

func (g *Gateway) Close() error {
	g.stopToolSync()
	if g.maintenance != nil {
		g.maintenance.Close()
	}
	if g.Runtime != nil {
		g.Runtime.Close()
	}
	result := errors.Join(g.upstream.Close(), g.tracer.Close())
	if err := g.storage.Close(); err != nil {
		result = errors.Join(result, fmt.Errorf("close sqlite: %w", err))
	}
	return result
}

func (g *Gateway) loadRegistry() error {
	repo := store.Registry(g.db)
	initial, err := repo.Load()
	if err != nil {
		return err
	}
	for i := range initial.Servers {
		server := &initial.Servers[i]
		if !catalog.ApplyBuiltinAuth(server) {
			continue
		}
		prefix := credentialPrefix(server.ID)
		refs := serverReferences(*server)
		err := g.credentials.UpdateKeysWithCommit(func(keys []string) (map[string]string, error) {
			remove := map[string]string{}
			for _, key := range keys {
				if name, ok := strings.CutPrefix(key, prefix); ok && !slices.Contains(refs, name) {
					remove[key] = ""
				}
			}
			return remove, nil
		}, func(secrets.KeyChanges) error { return repo.Save(initial) })
		if err != nil {
			return fmt.Errorf("apply built-in GitHub authentication: %w", err)
		}
	}
	g.registry = catalog.New(initial, repo.Save)
	return nil
}

func (g *Gateway) loadEvents() (err error) {
	if err := backfillAntigravityTraces(g.storage); err != nil {
		slog.Warn("backfill Antigravity trace groups", "error", err)
	}
	repo := store.Activity(g.storage)
	if err := g.loadReadiness(repo); err != nil {
		return err
	}
	g.activity, err = activity.New(readinessActivity{repo, &g.readiness}, g.encodeActivityDetail)
	return err
}

func invalid(message string) error { return fault.New(fault.Invalid, message, nil) }

// Model owns its state lock. This coordination prevents model configuration
// changing between maintenance fingerprint validation and catalog publication.
func (g *Gateway) SaveSettings(s model.Settings, key string, clearKey bool) error {
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	return g.model.SaveSettings(s, key, clearKey)
}
func (g *Gateway) SaveModelProfile(p model.ModelProfile, key string, clearKey bool) (model.ModelProfile, error) {
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	out, err := g.model.SaveModelProfile(p, key, clearKey)
	return out, err
}

// StoreModelProfile saves a profile without changing which one is active.
func (g *Gateway) StoreModelProfile(p model.ModelProfile, key string, clearKey bool) (model.ModelProfile, error) {
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	out, err := g.model.StoreModelProfile(p, key, clearKey)
	return out, err
}
func (g *Gateway) ActivateModelProfile(id string) (model.ModelProfile, error) {
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	out, err := g.model.ActivateModelProfile(id)
	return out, err
}
func (g *Gateway) DeleteModelProfile(id string) error {
	g.publicationConfigMu.Lock()
	defer g.publicationConfigMu.Unlock()
	return g.model.DeleteModelProfile(id)
}
