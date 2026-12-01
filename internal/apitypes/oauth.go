package apitypes

import "time"

type OAuthStartRequest struct{}

type OAuthStartResponse struct {
	SessionID        string    `json:"session_id"`
	ServerID         string    `json:"server_id"`
	AuthorizationURL string    `json:"authorization_url"`
	RedirectURL      string    `json:"redirect_url"`
	ExpiresAt        time.Time `json:"expires_at"`
	ExpiresIn        int       `json:"expires_in"`
}

type OAuthCompleteRequest struct {
	SessionID   string `json:"session_id"`
	CallbackURL string `json:"callback_url,omitempty"`
	Code        string `json:"code,omitempty"`
	State       string `json:"state,omitempty"`
	Iss         string `json:"iss,omitempty"`
}

type OAuthCompleteResponse struct {
	Authorized bool   `json:"authorized"`
	ServerID   string `json:"server_id"`
}
