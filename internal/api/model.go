package api

import (
	"context"
	"errors"
	"net/http"

	"github.com/DengNaichen/mcp-gateway/core/modelclient"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/model"
)

func (g *server) verifyModelConnection(ctx context.Context, w http.ResponseWriter, p model.ModelProfile, apiKey string, clearKey bool) bool {
	if err := g.gw.VerifyModelConnection(ctx, p, apiKey, clearKey); err != nil {
		if errors.Is(err, modelclient.ErrInvalid) {
			fail(w, err)
			return false
		}
		failWithDetail(w, "模型连接测试失败，未保存配置", g.gw.ErrorDetail(err), err)
		return false
	}
	return true
}

func (g *server) registerModel(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/settings", func(w http.ResponseWriter, r *http.Request) {
		settings, key := g.model.Config()
		respond(noStore(w), 200, apitypes.SettingsStatus{Settings: apitypes.Settings(settings), KeyConfigured: key, CredentialsPersistent: g.credentialsPersistent})
	})
	mux.HandleFunc("GET /api/model-profiles", func(w http.ResponseWriter, r *http.Request) {
		respond(noStore(w), 200, wireProfileList(g.model.ModelProfiles()))
	})
	mux.HandleFunc("PUT /api/settings", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.SaveSettingsRequest
		if err := decode(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		if err := g.gw.SaveSettings(domainSettings(in.Settings), in.APIKey, in.ClearKey); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.Saved{Saved: true})
	})
	mux.HandleFunc("PUT /api/model-profiles", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.SaveModelProfileRequest
		if err := decode(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		if !in.SkipPing && !g.verifyModelConnection(r.Context(), w, domainProfile(in.ModelProfile), in.APIKey, in.ClearKey) {
			return
		}
		save := g.gw.SaveModelProfile
		if in.KeepActive {
			save = g.gw.StoreModelProfile
		}
		saved, err := save(domainProfile(in.ModelProfile), in.APIKey, in.ClearKey)
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, wireProfile(saved))
	})
	mux.HandleFunc("POST /api/model-profiles/{id}/activate", func(w http.ResponseWriter, r *http.Request) {
		activated, err := g.gw.ActivateModelProfile(r.PathValue("id"))
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, wireProfile(activated))
	})
	mux.HandleFunc("DELETE /api/model-profiles/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := g.gw.DeleteModelProfile(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.Deleted{Deleted: true})
	})
}
