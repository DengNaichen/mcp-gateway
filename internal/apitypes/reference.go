package apitypes

type ReferencePack struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Enabled     bool     `json:"enabled"`
	Repos       []string `json:"repos"`
	Revision    string   `json:"revision,omitempty"`
	DocCount    int      `json:"doc_count"`
	ImportedAt  string   `json:"imported_at,omitempty"`
	UpdatedAt   string   `json:"updated_at,omitempty"`
}

// ReferencePackSummary is returned by the reference data plane.
type ReferencePackSummary struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	DocCount    int    `json:"doc_count"`
	Revision    string `json:"revision,omitempty"`
}

type SaveReferencePackRequest struct {
	ID          string   `json:"id"`
	Name        string   `json:"name"`
	Description string   `json:"description,omitempty"`
	Enabled     bool     `json:"enabled"`
	Repos       []string `json:"repos"`
}

type ReferenceDocInput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type ImportReferenceRequest struct {
	Files    []ReferenceDocInput       `json:"files"`
	Metadata *SaveReferencePackRequest `json:"metadata,omitempty"`
}

type ImportReferenceResult struct {
	Pack      ReferencePack `json:"pack"`
	Unchanged bool          `json:"unchanged"`
}

type ReadReferenceRequest struct {
	Pack     string    `json:"pack,omitempty"`
	Path     string    `json:"path,omitempty"`
	Offset   int       `json:"offset,omitempty"`
	Limit    int       `json:"limit,omitempty"`
	SimScope *SimScope `json:"sim_scope,omitempty"`
}

type ReadReferenceResult struct {
	Mode           string                 `json:"mode"`
	Packs          []ReferencePackSummary `json:"packs,omitempty"`
	Pack           string                 `json:"pack,omitempty"`
	Path           string                 `json:"path,omitempty"`
	Title          string                 `json:"title,omitempty"`
	SHA256         string                 `json:"sha256,omitempty"`
	Revision       string                 `json:"revision,omitempty"`
	Offset         int                    `json:"offset,omitempty"`
	Limit          int                    `json:"limit,omitempty"`
	TotalLines     int                    `json:"total_lines"`
	NextOffset     int                    `json:"next_offset,omitempty"`
	Truncated      bool                   `json:"truncated"`
	GeneratedIndex bool                   `json:"generated_index"`
	Markdown       string                 `json:"markdown,omitempty"`
}
