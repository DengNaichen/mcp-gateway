package gateway

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"gatewaylab/internal/access"
	"gatewaylab/internal/activity"
	"gatewaylab/internal/fault"
	"gatewaylab/internal/reference"
	"gatewaylab/internal/registry"
	"gatewaylab/internal/scope"
	"gatewaylab/internal/store"
)

const maxReferencePacks = 64

type ImportReferenceResult struct {
	Pack      reference.Pack `json:"pack"`
	Unchanged bool           `json:"unchanged"`
}

func (g *Gateway) ReferencePacks() ([]reference.Pack, error) {
	return store.ReferencePacks[reference.Pack](g.db).List()
}

func (g *Gateway) validateReferencePack(pack *reference.Pack) error {
	pack.Name = strings.TrimSpace(pack.Name)
	if !registry.ValidID(pack.ID) || !utf8.ValidString(pack.Name) || pack.Name == "" || utf8.RuneCountInString(pack.Name) > 128 {
		return invalid("A reference pack requires a valid ID and a name of 1–128 characters")
	}
	if !utf8.ValidString(pack.Description) || utf8.RuneCountInString(pack.Description) > 1024 {
		return invalid("Reference pack description must be valid UTF-8 and at most 1024 characters")
	}
	seen := make(map[string]bool, len(pack.Repos))
	pack.Repos = slices.DeleteFunc(slices.Clone(pack.Repos), func(id string) bool {
		duplicate := seen[id]
		seen[id] = true
		return duplicate
	})
	if len(pack.Repos) == 0 || (slices.Contains(pack.Repos, "*") && len(pack.Repos) != 1) {
		return invalid("Reference repos must contain a single wildcard or bound repository IDs")
	}
	for _, id := range pack.Repos {
		if id != "*" && !g.scope.HasRepository(id) {
			return invalid("Reference repos must contain bound repository IDs")
		}
	}
	return nil
}

func checkReferencePackCapacity(tx store.DBTX) error {
	count, err := store.ReferenceDocs(tx).CountPacks()
	if err != nil {
		return err
	}
	if count >= maxReferencePacks {
		return invalid("Reference pack limit reached")
	}
	return nil
}

func (g *Gateway) SaveReferencePack(pack reference.Pack) (reference.Pack, error) {
	if err := g.validateReferencePack(&pack); err != nil {
		return reference.Pack{}, err
	}
	err := store.RunTx(g.db, func(tx store.DBTX) error {
		packs := store.ReferencePacks[reference.Pack](tx)
		current, err := packs.Get(pack.ID)
		if errors.Is(err, store.ErrNotFound) {
			if err := checkReferencePackCapacity(tx); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		pack.Revision, pack.DocCount, pack.ImportedAt = current.Revision, current.DocCount, current.ImportedAt
		pack.UpdatedAt = time.Now().UTC().Format(time.RFC3339Nano)
		return packs.Put(pack.ID, pack)
	})
	return pack, err
}

func (g *Gateway) DeleteReferencePack(id string) error {
	if !registry.ValidID(id) {
		return invalid("Invalid reference pack ID")
	}
	return store.ReferencePacks[reference.Pack](g.db).Delete(id)
}

func (g *Gateway) ImportReferencePack(id string, files []reference.DocInput) (ImportReferenceResult, error) {
	return g.importReferencePack(id, files, nil)
}

// ImportReferencePackWithMetadata saves a pack and its snapshot together so
// the previous revision is never served under new permissions.
func (g *Gateway) ImportReferencePackWithMetadata(pack reference.Pack, files []reference.DocInput) (ImportReferenceResult, error) {
	if err := g.validateReferencePack(&pack); err != nil {
		return ImportReferenceResult{}, err
	}
	return g.importReferencePack(pack.ID, files, &pack)
}

func (g *Gateway) importReferencePack(id string, files []reference.DocInput, metadata *reference.Pack) (ImportReferenceResult, error) {
	if !registry.ValidID(id) {
		return ImportReferenceResult{}, invalid("Invalid reference pack ID")
	}
	if len(files) == 0 {
		return ImportReferenceResult{}, invalid("Reference snapshot requires at least one Markdown file")
	}
	files = slices.Clone(files)
	for i := range files {
		files[i].Path = norm.NFC.String(files[i].Path)
	}
	docs, revision, err := reference.ValidateSnapshot(files, g.importKnownSecrets())
	if err != nil {
		return ImportReferenceResult{}, invalid(err.Error())
	}
	rows := make([]store.ReferenceDocRow, 0, len(docs))
	for _, doc := range docs {
		rows = append(rows, store.ReferenceDocRow{RelPath: doc.RelPath, Title: doc.Title, SHA256: doc.SHA256, Content: doc.Content})
	}
	var result ImportReferenceResult
	err = store.RunTx(g.db, func(tx store.DBTX) error {
		packs := store.ReferencePacks[reference.Pack](tx)
		pack, err := packs.Get(id)
		newPack := errors.Is(err, store.ErrNotFound)
		if newPack {
			if metadata == nil {
				return referenceNotFound()
			}
			if err := checkReferencePackCapacity(tx); err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		metadataChanged := metadata != nil && (pack.Name != metadata.Name ||
			pack.Description != metadata.Description || pack.Enabled != metadata.Enabled ||
			!slices.Equal(pack.Repos, metadata.Repos))
		result.Unchanged = revision == pack.Revision
		if result.Unchanged && !metadataChanged {
			result.Pack = pack
			return nil
		}
		now := time.Now().UTC().Format(time.RFC3339Nano)
		if metadataChanged {
			pack.Name, pack.Description, pack.Enabled, pack.Repos = metadata.Name, metadata.Description, metadata.Enabled, metadata.Repos
		}
		if !result.Unchanged {
			pack.Revision, pack.DocCount, pack.ImportedAt = revision, len(docs), now
		}
		pack.ID, pack.UpdatedAt = id, now
		if err := packs.Put(id, pack); err != nil {
			return err
		}
		if !result.Unchanged {
			if err := store.ReferenceDocs(tx).Replace(id, rows); err != nil {
				return fmt.Errorf("replace reference snapshot: %w", err)
			}
		}
		result.Pack = pack
		return nil
	})
	return result, err
}

func referenceNotFound() error {
	return fault.WithCode(fault.New(fault.NotFound, "Reference not found", nil), "reference_not_found")
}

type ReadReferenceRequest struct {
	Pack   string `json:"pack,omitempty"`
	Path   string `json:"path,omitempty"`
	Offset int    `json:"offset,omitempty"`
	Limit  int    `json:"limit,omitempty"`
}

type ReadReferenceResult struct {
	Mode           string                  `json:"mode"`
	Packs          []reference.PackSummary `json:"packs,omitempty"`
	Pack           string                  `json:"pack,omitempty"`
	Path           string                  `json:"path,omitempty"`
	Title          string                  `json:"title,omitempty"`
	SHA256         string                  `json:"sha256,omitempty"`
	Revision       string                  `json:"revision,omitempty"`
	Offset         int                     `json:"offset,omitempty"`
	Limit          int                     `json:"limit,omitempty"`
	TotalLines     int                     `json:"total_lines"`
	NextOffset     int                     `json:"next_offset,omitempty"`
	Truncated      bool                    `json:"truncated"`
	GeneratedIndex bool                    `json:"generated_index"`
	Markdown       string                  `json:"markdown,omitempty"`
}

func (g *Gateway) ReadReference(ctx context.Context, req ReadReferenceRequest) (out ReadReferenceResult, retErr error) {
	started := time.Now()
	ev := scope.EventForContext(ctx)
	rule := "scope:" + referenceRepoKey(ev)
	defer func() {
		g.recordReferenceRead(ctx, started, ev, req, out, rule, retErr)
	}()
	if err := g.scope.CheckExecutionScope(ctx); err != nil {
		ev.Status = "missing"
		return out, err
	}
	sc := g.scope.ExecutionScope(ctx)
	principal, _ := access.PrincipalFrom(ctx)
	mode := reference.Scoped
	if sc.Mode == scope.ModeBypass || scope.HasInternalBypass(ctx) {
		mode = reference.Bypass
	}
	shared := g.access != nil

	retErr = store.RunTx(g.db, func(tx store.DBTX) error {
		packs := store.ReferencePacks[reference.Pack](tx)
		if req.Pack == "" {
			all, err := packs.List()
			if err != nil {
				return err
			}
			out.Mode = "list"
			for _, pack := range all {
				if reference.Visible(pack, principal.References, shared, mode, ev.RepoID) {
					out.Packs = append(out.Packs, pack.Summary())
				}
			}
			slices.SortFunc(out.Packs, func(a, b reference.PackSummary) int { return strings.Compare(a.ID, b.ID) })
			out.Markdown = reference.RenderPackList(out.Packs)
			return nil
		}
		pack, err := packs.Get(req.Pack)
		switch {
		case errors.Is(err, store.ErrNotFound):
			rule = "not_found"
			return referenceNotFound()
		case err != nil:
			return err
		case !pack.Enabled:
			rule = "pack_disabled"
			return referenceNotFound()
		case !reference.Visible(pack, principal.References, shared, reference.Bypass, ev.RepoID):
			rule = "identity"
			return referenceNotFound()
		case !reference.Visible(pack, principal.References, shared, mode, ev.RepoID):
			return referenceNotFound()
		}

		doc, generated, err := readReferenceDoc(store.ReferenceDocs(tx), pack, req.Path)
		if errors.Is(err, store.ErrNotFound) {
			rule = "not_found"
			return referenceNotFound()
		}
		if err != nil {
			return err
		}
		offset, limit := reference.PageBounds(req.Offset, req.Limit)
		text, total, next, truncated := reference.Page(doc.Content, offset, limit)
		out = ReadReferenceResult{
			Mode: "document", Pack: pack.ID, Path: doc.RelPath, Title: doc.Title, SHA256: doc.SHA256, Revision: pack.Revision,
			Offset: offset, Limit: limit, TotalLines: total, NextOffset: next, Truncated: truncated,
			GeneratedIndex: generated, Markdown: text,
		}
		return nil
	})
	return out, retErr
}

func readReferenceDoc(docs store.ReferenceDocRepository, pack reference.Pack, rawPath string) (store.ReferenceDocRow, bool, error) {
	if rawPath != "" {
		rel, err := normalizeReferenceReadPath(rawPath)
		if err != nil {
			return store.ReferenceDocRow{}, false, store.ErrNotFound
		}
		doc, err := docs.Get(pack.ID, rel)
		return doc, false, err
	}
	rows, err := docs.ListMeta(pack.ID)
	if err != nil {
		return store.ReferenceDocRow{}, false, err
	}
	metas := make([]reference.DocMeta, 0, len(rows))
	for _, row := range rows {
		metas = append(metas, reference.DocMeta(row))
	}
	if entry, ok := reference.EntryPath(metas); ok {
		doc, err := docs.Get(pack.ID, entry)
		return doc, false, err
	}
	index := reference.RenderIndex(pack, metas)
	return store.ReferenceDocRow{Title: pack.Name, SHA256: reference.Digest(index), Content: index}, true, nil
}

func normalizeReferenceReadPath(raw string) (string, error) {
	raw, _, _ = strings.Cut(raw, "#")
	if decoded, err := url.PathUnescape(raw); err == nil {
		raw = decoded
	}
	for strings.HasPrefix(raw, "./") {
		raw = raw[2:]
	}
	return reference.NormalizePath(norm.NFC.String(raw))
}

// RecordReferenceRejection covers requests rejected by a transport before ReadReference.
func (g *Gateway) RecordReferenceRejection(ctx context.Context, started time.Time, req ReadReferenceRequest, ev scope.EventScope, err error) {
	rule := "invalid_request"
	var scopeErr *scope.Error
	if errors.As(err, &scopeErr) {
		rule = "scope:" + referenceRepoKey(ev)
	}
	g.recordReferenceRead(ctx, started, ev, req, ReadReferenceResult{}, rule, err)
}

func referenceRepoKey(ev scope.EventScope) string {
	if ev.RepoID == "" {
		return "*"
	}
	return ev.RepoID
}

func (g *Gateway) recordReferenceRead(ctx context.Context, started time.Time, ev scope.EventScope, req ReadReferenceRequest, out ReadReferenceResult, rule string, err error) {
	decision, status := "allow", "success"
	if err != nil {
		decision, status = "deny", "error"
	}
	pack := req.Pack
	if !registry.ValidID(pack) {
		pack = ""
	}
	path, _ := normalizeReferenceReadPath(req.Path)
	if out.Path != "" {
		path = out.Path
	}
	offset, limit := reference.PageBounds(req.Offset, req.Limit)
	g.activity.RecordAudit("reference", access.RequestActor(ctx, ""), status, "Read reference", started, activity.AuditMeta{
		RepoID: ev.RepoID, ServiceID: pack, Protocol: "reference", Action: "read", Decision: decision, RuleID: rule,
	}, map[string]any{
		"pack": pack, "path": path, "sha256": out.SHA256, "revision": out.Revision,
		"offset": offset, "limit": limit, "scope": ev,
	})
}
