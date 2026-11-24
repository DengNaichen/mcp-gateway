package api

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"
	"unicode/utf8"

	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/gateway"
	"gatewaylab/internal/reference"
	"gatewaylab/internal/scope"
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
	mux.HandleFunc("POST /api/references/read", func(w http.ResponseWriter, r *http.Request) {
		started := time.Now()
		var in apitypes.ReadReferenceRequest
		raw, err := decodeRaw(w, r, &in)
		ctx := r.Context()
		req := domainReadReferenceRequest(in)
		agent := r.URL.Query().Get("agent")
		if err != nil {
			g.gw.RecordReferenceRejection(ctx, started, req, rejectedScopeEvent(agent, err), err)
			fail(w, err)
			return
		}
		scopedCtx, err := g.resolveRESTScope(ctx, r, "read_reference", raw, mapPtr(in.SimScope, domainSimScope))
		if err != nil {
			g.gw.RecordReferenceRejection(ctx, started, req, rejectedScopeEvent(agent, err), err)
			fail(w, err)
			return
		}
		out, err := g.gw.ReadReference(scopedCtx, req)
		if err != nil {
			fail(w, err)
			return
		}
		respond(w, http.StatusOK, wireReadReferenceResult(out))
	})
}

// rejectedScopeEvent describes a rejection before a scope could be resolved.
func rejectedScopeEvent(agent string, err error) scope.EventScope {
	event := scope.EventScope{Agent: agent, Status: "invalid"}
	var scopeErr *scope.Error
	if errors.As(err, &scopeErr) {
		switch scopeErr.Code {
		case "scope_required":
			event.Status = "missing"
		case "ambiguous_workspace":
			event.Status = "ambiguous"
		}
	}
	return event
}

func referenceMarkdown(out gateway.ReadReferenceResult) string {
	if out.Mode == "list" {
		if len(out.Packs) == 0 {
			return "No reference packs available.\n"
		}
		var text strings.Builder
		for _, pack := range out.Packs {
			fmt.Fprintf(&text, "- **%s** — %s (%d documents)\n", pack.ID, reference.MarkdownLabel(pack.Name), pack.DocCount)
		}
		return text.String()
	}
	path := out.Path
	if out.GeneratedIndex {
		path = "generated-index"
	}
	link := url.URL{Path: path}
	first, last := 0, 0
	if out.Markdown != "" {
		first = out.Offset
		last = first + strings.Count(out.Markdown, "\n")
		if strings.HasSuffix(out.Markdown, "\n") {
			last--
		}
	}
	return fmt.Sprintf("<!-- ref: %s/%s@%.12s · lines %d-%d/%d · next_offset=%d -->\n\n%s",
		out.Pack, link.EscapedPath(), out.SHA256, first, last, out.TotalLines, out.NextOffset, out.Markdown)
}
