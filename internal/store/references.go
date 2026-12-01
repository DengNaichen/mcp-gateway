package store

import "database/sql"

type ReferenceDocRow struct {
	RelPath, Title, SHA256, Content string
}

type ReferenceDocMetaRow struct {
	RelPath, Title, SHA256 string
}

type ReferenceDocRepository struct{ db DBTX }

func ReferenceDocs(db DBTX) ReferenceDocRepository { return ReferenceDocRepository{db: db} }

// Replace atomically replaces a snapshot. When passed a transaction, the
// caller commits or rolls back the replacement with the pack definition.
func (r ReferenceDocRepository) Replace(packID string, docs []ReferenceDocRow) error {
	if db, ok := r.db.(*sql.DB); ok {
		return RunTx(db, func(tx DBTX) error {
			return ReferenceDocs(tx).Replace(packID, docs)
		})
	}
	if _, err := r.db.Exec("DELETE FROM reference_docs WHERE pack_id=?", packID); err != nil {
		return err
	}
	for _, doc := range docs {
		if _, err := r.db.Exec("INSERT INTO reference_docs(pack_id,rel_path,title,sha256,content) VALUES(?,?,?,?,?)",
			packID, doc.RelPath, doc.Title, doc.SHA256, doc.Content); err != nil {
			return err
		}
	}
	return nil
}

func (r ReferenceDocRepository) ListMeta(packID string) ([]ReferenceDocMetaRow, error) {
	rows, err := r.db.Query("SELECT rel_path,title,sha256 FROM reference_docs WHERE pack_id=? ORDER BY rel_path", packID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	var docs []ReferenceDocMetaRow
	for rows.Next() {
		var doc ReferenceDocMetaRow
		if err := rows.Scan(&doc.RelPath, &doc.Title, &doc.SHA256); err != nil {
			return nil, err
		}
		docs = append(docs, doc)
	}
	return docs, rows.Err()
}

func (r ReferenceDocRepository) Get(packID, relPath string) (ReferenceDocRow, error) {
	doc := ReferenceDocRow{RelPath: relPath}
	err := r.db.QueryRow("SELECT title,sha256,content FROM reference_docs WHERE pack_id=? AND rel_path=?", packID, relPath).
		Scan(&doc.Title, &doc.SHA256, &doc.Content)
	return doc, wrapNotFound(err)
}

func (r ReferenceDocRepository) CountPacks() (int, error) {
	var count int
	err := r.db.QueryRow("SELECT COUNT(*) FROM reference_packs").Scan(&count)
	return count, err
}
