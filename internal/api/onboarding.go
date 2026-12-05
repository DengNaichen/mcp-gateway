package api

import (
	"errors"
	"net/http"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/gateway"
)

func (g *server) registerSetup(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/setup/status", func(w http.ResponseWriter, r *http.Request) {
		status, err := g.gw.Setup()
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, wireSetup(status))
	})
	mux.HandleFunc("POST /api/setup/source", func(w http.ResponseWriter, r *http.Request) {
		var source apitypes.Server
		if err := decode(w, r, &source); err != nil {
			fail(w, err)
			return
		}
		check, err := g.gw.TestSource(r.Context(), domainServer(source))
		if err != nil {
			if check.Message == "" {
				check.Message = "工具来源配置有误"
			}
			// source_saved_unverified is the only code a saved source reports,
			// so a client can tell "added, not connected" from "not added".
			code := errorCode(err, "")
			var setupErr *gateway.SetupSourceError
			if errors.As(err, &setupErr) && setupErr.Saved {
				code = "source_saved_unverified"
			}
			respond(w, 400, apitypes.Error{Error: check.Message, Detail: g.gw.ErrorDetail(err), Code: code})
			return
		}
		respond(w, 200, wireCheck(check))
	})
	mux.HandleFunc("POST /api/servers/{id}/tools", func(w http.ResponseWriter, r *http.Request) {
		var input apitypes.EnableToolsRequest
		if err := decode(w, r, &input); err != nil {
			fail(w, err)
			return
		}
		if err := g.gw.EnableTools(r.PathValue("id"), input.IDs); err != nil {
			fail(w, err)
			return
		}
		respond(w, 200, apitypes.Saved{Saved: true})
	})
	mux.HandleFunc("POST /api/model/ping", func(w http.ResponseWriter, r *http.Request) {
		var input apitypes.PingModelRequest
		if err := decode(w, r, &input); err != nil {
			fail(w, err)
			return
		}
		result, err := g.gw.PingModel(r.Context(), domainSettings(input.Settings), input.ProfileID, input.APIKey, input.ClearKey)
		if err != nil {
			failWithDetail(w, "模型连接测试失败", g.gw.ErrorDetail(err), err)
			return
		}
		respond(w, 200, wirePing(result))
	})
	mux.HandleFunc("POST /api/setup/model", func(w http.ResponseWriter, r *http.Request) {
		var input apitypes.SetupModelRequest
		if err := decode(w, r, &input); err != nil {
			fail(w, err)
			return
		}
		result, err := g.gw.SetupModel(r.Context(), domainSettings(input.Settings), input.APIKey, input.ClearKey, input.Intent)
		if err != nil {
			// model_saved_unverified is the only code saved settings report.
			// Every other failure left the settings as they were, whether the
			// values were rejected, the model did not answer or the save
			// failed: it keeps the code that explains it (model_rate_limited,
			// ...) and falls back to model_not_saved.
			msg, detail, code := "", "", errorCode(err, "model_not_saved")
			var setupErr *gateway.SetupModelError
			if errors.As(err, &setupErr) {
				msg, detail = "模型连接测试失败，未保存配置", g.gw.ErrorDetail(setupErr.Err)
				if setupErr.Saved {
					msg, code = "配置已保存，模型路由尚未试通", "model_saved_unverified"
				}
			}
			failWithCode(w, msg, detail, code, err)
			return
		}
		respond(w, 200, wireDiscoverResult(result))
	})
}
