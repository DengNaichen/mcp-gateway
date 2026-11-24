package api

import (
	"net/http"
	"unicode/utf8"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/reference"
)

func (g *server) registerReferences(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/references", func(w http.ResponseWriter, _ *http.Request) {
		packs, err := g.gw.ReferencePacks()
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, mapSlice(packs, wireReferencePack))
	})
	mux.HandleFunc("PUT /api/references", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.SaveReferencePackRequest
		if err := decode(w, r, &in); err != nil {
			fail(w, err)
			return
		}
		pack, err := g.gw.SaveReferencePack(reference.Pack{
			ID: in.ID, Name: in.Name, Description: in.Description, Enabled: in.Enabled, Repos: in.Repos,
		})
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, wireReferencePack(pack))
	})
	mux.HandleFunc("DELETE /api/references/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := g.gw.DeleteReferencePack(r.PathValue("id")); err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, apitypes.Deleted{Deleted: true})
	})
	mux.HandleFunc("POST /api/references/{id}/import", func(w http.ResponseWriter, r *http.Request) {
		var in apitypes.ImportReferenceRequest
		raw, err := decodeRawLimit(w, r, &in, 20<<20)
		if err != nil {
			fail(w, err)
			return
		}
		if !utf8.Valid(raw) || in.Files == nil {
			fail(w, invalid("Reference snapshot requires a files array encoded as UTF-8"))
			return
		}
		out, err := g.gw.ImportReferencePack(r.PathValue("id"), mapSlice(in.Files, func(doc apitypes.ReferenceDocInput) reference.DocInput { return reference.DocInput(doc) }))
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, wireImportReferenceResult(out))
	})
}
