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
	Files []ReferenceDocInput `json:"files"`
}

type ImportReferenceResult struct {
	Pack      ReferencePack `json:"pack"`
	Unchanged bool          `json:"unchanged"`
}
