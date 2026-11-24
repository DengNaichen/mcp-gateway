package gateway

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/unicode/norm"

	"gatewaylab/internal/fault"
	"gatewaylab/internal/reference"
	"gatewaylab/internal/registry"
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

func (g *Gateway) SaveReferencePack(pack reference.Pack) (reference.Pack, error) {
	pack.Name = strings.TrimSpace(pack.Name)
	if !registry.ValidID(pack.ID) || !utf8.ValidString(pack.Name) || pack.Name == "" || utf8.RuneCountInString(pack.Name) > 128 {
		return reference.Pack{}, invalid("A reference pack requires a valid ID and a name of 1–128 characters")
	}
	if len(pack.Repos) == 0 || (slices.Contains(pack.Repos, "*") && len(pack.Repos) != 1) {
		return reference.Pack{}, invalid("Reference repos must contain a single wildcard or bound repository IDs")
	}
	for _, id := range pack.Repos {
		if id != "*" && !g.scope.HasRepository(id) {
			return reference.Pack{}, invalid("Reference repos must contain bound repository IDs")
		}
	}
	pack.Repos = slices.Clone(pack.Repos)
	err := store.RunTx(g.db, func(tx store.DBTX) error {
		packs := store.ReferencePacks[reference.Pack](tx)
		current, err := packs.Get(pack.ID)
		if errors.Is(err, store.ErrNotFound) {
			count, countErr := store.ReferenceDocs(tx).CountPacks()
			if countErr != nil {
				return countErr
			}
			if count >= maxReferencePacks {
				return invalid("Reference pack limit reached")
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
	if !registry.ValidID(id) {
		return ImportReferenceResult{}, invalid("Invalid reference pack ID")
	}
	files = slices.Clone(files)
	for i := range files {
		files[i].Path = norm.NFC.String(files[i].Path)
	}
	docs, revision, err := reference.ValidateSnapshot(files, g.knownSecrets())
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
		if errors.Is(err, store.ErrNotFound) {
			return referenceNotFound()
		}
		if err != nil {
			return err
		}
		if revision == pack.Revision {
			result = ImportReferenceResult{Pack: pack, Unchanged: true}
			return nil
		}
		if err := store.ReferenceDocs(tx).Replace(id, rows); err != nil {
			return fmt.Errorf("replace reference snapshot: %w", err)
		}
		pack.Revision, pack.DocCount = revision, len(docs)
		pack.ImportedAt = time.Now().UTC().Format(time.RFC3339Nano)
		pack.UpdatedAt = pack.ImportedAt
		result.Pack = pack
		return packs.Put(id, pack)
	})
	return result, err
}

func referenceNotFound() error {
	return fault.WithCode(fault.New(fault.NotFound, "Reference not found", nil), "reference_not_found")
}
