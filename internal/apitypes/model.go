package apitypes

// Settings is the active routing model configuration.
type Settings struct {
	BaseURL        string `json:"base_url"`
	Model          string `json:"model"`
	MaxTools       int    `json:"max_tools"`
	TimeoutSeconds int    `json:"timeout_seconds"`
}

// SettingsStatus is returned by GET /api/settings: the active settings plus the
// key and credential-store state Bootstrap reports next to them.
type SettingsStatus struct {
	Settings
	KeyConfigured         bool `json:"key_configured"`
	CredentialsPersistent bool `json:"credentials_persistent"`
}

// ModelProfileList is returned by GET /api/model-profiles. ActiveID names the
// profile whose Active flag is set.
type ModelProfileList struct {
	Items    []ModelProfile `json:"items"`
	ActiveID string         `json:"active_id"`
}

// ModelProfile is a saved routing model configuration. API keys are write-only.
type ModelProfile struct {
	ID             string `json:"id"`
	BaseURL        string `json:"base_url"`
	Model          string `json:"model"`
	MaxTools       int    `json:"max_tools"`
	TimeoutSeconds int    `json:"timeout_seconds"`
	Active         bool   `json:"active"`
	KeyConfigured  bool   `json:"key_configured"`
	UpdatedAt      string `json:"updated_at,omitempty"`
}

// KeyUpdate carries a write-only API key change alongside model settings.
type KeyUpdate struct {
	APIKey   string `json:"api_key,omitempty"`
	ClearKey bool   `json:"clear_key,omitempty"`
}

// SaveSettingsRequest is sent to PUT /api/settings.
type SaveSettingsRequest struct {
	Settings
	KeyUpdate
}

// SaveModelProfileRequest is sent to PUT /api/model-profiles. An ID saves
// the profile that has it, or creates one under it. Without an ID the save
// updates the profile with the same base URL and model, or creates one.
type SaveModelProfileRequest struct {
	ModelProfile
	KeyUpdate
	// SkipPing saves without the live connectivity check. Field validation
	// still applies.
	SkipPing bool `json:"skip_ping,omitempty"`
	// KeepActive saves without making this profile the active one. Editing
	// the profile that is already active still updates the active settings.
	KeepActive bool `json:"keep_active,omitempty"`
}

// PingModelRequest is sent to POST /api/model/ping.
type PingModelRequest struct {
	Settings
	ProfileID string `json:"profile_id,omitempty"`
	KeyUpdate
}

// SetupModelRequest is sent to POST /api/setup/model.
type SetupModelRequest struct {
	Settings
	KeyUpdate
	Intent string `json:"intent,omitempty"`
}

// PingModelResult is returned by POST /api/model/ping.
type PingModelResult struct {
	OK         bool   `json:"ok"`
	Model      string `json:"model"`
	DurationMS int64  `json:"duration_ms"`
}
