package instance

type instanceMode string

const (
	ModeOwned    instanceMode = "owned"
	ModeAttached instanceMode = "attached"
)

type Connection struct {
	Mode       instanceMode
	ListenAddr string
	UIURL      string
	MCPURL     string
	DataDir    string
}
