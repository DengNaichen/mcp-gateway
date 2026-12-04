package apitypes

import "time"

type ReadinessStatus string

const (
	ReadinessDemo               ReadinessStatus = "demo"
	ReadinessDisabled           ReadinessStatus = "disabled"
	ReadinessMissingCredentials ReadinessStatus = "missing_credentials"
	ReadinessOAuthRequired      ReadinessStatus = "oauth_required"
	ReadinessConnectionFailed   ReadinessStatus = "connection_failed"
	ReadinessInvokeFailed       ReadinessStatus = "invoke_failed"
	ReadinessUnverified         ReadinessStatus = "unverified"
	ReadinessNoOpenTools        ReadinessStatus = "no_open_tools"
	ReadinessReady              ReadinessStatus = "ready"
)

type ReadinessAction string

const (
	ReadinessNoAction        ReadinessAction = "none"
	ReadinessFillCredentials ReadinessAction = "fill_credentials"
	ReadinessSignIn          ReadinessAction = "oauth_sign_in"
	ReadinessTestConnection  ReadinessAction = "test_connection"
	ReadinessOpenReadOnly    ReadinessAction = "open_read_only_tools"
	ReadinessOpenTools       ReadinessAction = "open_tools"
)

// ServiceReadiness is the gateway assessment for one service in SetupStatus.
type ServiceReadiness struct {
	Status        ReadinessStatus       `json:"status"`
	Action        ReadinessAction       `json:"action"`
	Credentials   ServerCredentials     `json:"credentials"`
	MissingVars   []string              `json:"missing_vars,omitempty"`
	InvokeFailure *ServiceInvokeFailure `json:"invoke_failure,omitempty"`
	ToolCount     int                   `json:"tool_count"`
	EnabledTools  int                   `json:"enabled_tools"`
}

type ServiceInvokeFailure struct {
	Time   time.Time `json:"time"`
	ToolID string    `json:"tool_id"`
	Detail string    `json:"detail,omitempty"`
}
