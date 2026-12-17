package workspace

import (
	"bytes"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/DengNaichen/mcp-gateway/internal/argbind"
	"github.com/DengNaichen/mcp-gateway/internal/buildinfo"
)

const (
	TokenVersion   = 1
	TokenTTL       = 60 * time.Second
	ScopeKeyLength = 32
	ScopeKeyFile   = "scope.key"
	// MaxHostIDLength bounds host-provided session, turn and tool call IDs.
	MaxHostIDLength = 256
)

var (
	ErrScopeKeyMissing = errors.New("scope key is not initialized")
	ErrTokenInvalid    = errors.New("scope token is invalid")
)

// HookAgents are clients with an installable gateway scope hook.
var HookAgents = []string{"codex", "claude", "cursor", "opencode", "pi", "antigravity"}

// GeminiAgent identifies the manually configured Gemini for Mac MCP connection.
// It carries an audit label only and does not sign workspace scope.
const GeminiAgent = "gemini"

// KnownAgents also includes clients that sign scope without an installed hook.
var KnownAgents = append(slices.Clone(HookAgents), "gatewayctl")

func IsKnownAgent(agent string) bool {
	return slices.Contains(KnownAgents, agent)
}

// ContextFieldForSlug returns the channel-isolated top-level argument key:
// "_gw_ctx" for "mcp-gateway" and "_gw_ctx_mcp_gateway_dev" for "mcp-gateway-dev".
func ContextFieldForSlug(slug string) string {
	slug = strings.TrimSpace(slug)
	if slug == "" || slug == "mcp-gateway" {
		return "_gw_ctx"
	}
	var b strings.Builder
	b.WriteString("_gw_ctx_")
	for _, r := range slug {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	return b.String()
}

// CurrentContextField returns the reserved top-level field for the compiled channel.
func CurrentContextField() string {
	return ContextFieldForSlug(buildinfo.Current().Slug)
}

type Claims struct {
	InstallationID string `json:"installation_id,omitempty"`
	V              int    `json:"v"`
	Channel        string `json:"channel"`
	Agent          string `json:"agent"`
	Cwd            string `json:"cwd,omitempty"`
	Ambiguous      bool   `json:"ambiguous,omitempty"`
	Op             string `json:"op"`
	ArgsHash       string `json:"args_hash"`
	SID            string `json:"sid,omitempty"`
	// Turn identifies the host agent's current user turn (one user message and
	// every tool call made while answering it); CallID identifies the host's
	// tool call. Both are opaque host identifiers used only to correlate traces.
	Turn   string `json:"turn,omitempty"`
	CallID string `json:"call_id,omitempty"`
	IAT    int64  `json:"iat"`
	EXP    int64  `json:"exp"`
	JTI    string `json:"jti"`
}

type VerifyParams struct {
	Channel    string
	URLAgent   string
	AllowedOps []string
	ArgsHash   string
}

func NewJTI() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate jti: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// SignToken encodes and signs Claims into "v1.<b64url(claims)>.<b64url(hmac_sha256)>".
func SignToken(key []byte, claims Claims) (string, error) {
	if len(key) != ScopeKeyLength {
		return "", fmt.Errorf("invalid scope key length %d", len(key))
	}
	if claims.V == 0 {
		claims.V = TokenVersion
	}
	if claims.Channel == "" {
		claims.Channel = buildinfo.Current().Channel
	}
	if !IsKnownAgent(claims.Agent) {
		return "", fmt.Errorf("unknown agent %q", claims.Agent)
	}
	if claims.Op == "" || claims.ArgsHash == "" {
		return "", errors.New("claims require op and args_hash")
	}
	if !claims.Ambiguous && strings.TrimSpace(claims.Cwd) == "" {
		return "", errors.New("non-ambiguous claims require cwd")
	}
	now := time.Now().Unix()
	if claims.IAT == 0 {
		claims.IAT = now
	}
	if claims.EXP == 0 {
		claims.EXP = claims.IAT + int64(TokenTTL/time.Second)
	}
	if claims.JTI == "" {
		jti, err := NewJTI()
		if err != nil {
			return "", err
		}
		claims.JTI = jti
	}

	payloadJSON, err := json.Marshal(claims)
	if err != nil {
		return "", fmt.Errorf("marshal claims: %w", err)
	}
	payloadB64 := base64.RawURLEncoding.EncodeToString(payloadJSON)
	signingInput := "v1." + payloadB64

	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(signingInput))
	sigB64 := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))

	return signingInput + "." + sigB64, nil
}

// VerifyToken verifies the HMAC signature and claim invariants of a v1 scope token.
func VerifyToken(key []byte, token string, expected VerifyParams, now time.Time) (Claims, error) {
	claims, err := decodeVerifiedTokenClaims(key, token)
	if err != nil {
		return Claims{}, err
	}
	if err := validateTokenClaims(claims, expected, now); err != nil {
		return Claims{}, err
	}
	return claims, nil
}

func decodeVerifiedTokenClaims(key []byte, token string) (Claims, error) {
	if len(key) != ScopeKeyLength {
		return Claims{}, fmt.Errorf("%w: key not ready", ErrTokenInvalid)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 || parts[0] != "v1" || parts[1] == "" || parts[2] == "" {
		return Claims{}, fmt.Errorf("%w: malformed token envelope", ErrTokenInvalid)
	}
	// The decoder ignores \r and \n and accepts non-zero trailing bits; require the
	// canonical encoding so each signature has exactly one valid token string.
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	if err != nil || len(sig) != sha256.Size || base64.RawURLEncoding.EncodeToString(sig) != parts[2] {
		return Claims{}, fmt.Errorf("%w: invalid signature encoding", ErrTokenInvalid)
	}

	signingInput := parts[0] + "." + parts[1]
	mac := hmac.New(sha256.New, key)
	_, _ = mac.Write([]byte(signingInput))
	if !hmac.Equal(sig, mac.Sum(nil)) {
		return Claims{}, fmt.Errorf("%w: signature mismatch", ErrTokenInvalid)
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return Claims{}, fmt.Errorf("%w: invalid payload encoding", ErrTokenInvalid)
	}
	dec := json.NewDecoder(bytes.NewReader(payloadBytes))
	dec.DisallowUnknownFields()
	var claims Claims
	if err := dec.Decode(&claims); err != nil {
		return Claims{}, fmt.Errorf("%w: invalid claims JSON", ErrTokenInvalid)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return Claims{}, fmt.Errorf("%w: trailing claims data", ErrTokenInvalid)
	}
	return claims, nil
}

func validateTokenClaims(claims Claims, expected VerifyParams, now time.Time) error {
	if claims.V != TokenVersion {
		return fmt.Errorf("%w: unsupported version %d", ErrTokenInvalid, claims.V)
	}
	wantChannel := expected.Channel
	if wantChannel == "" {
		wantChannel = buildinfo.Current().Channel
	}
	if claims.Channel != wantChannel {
		return fmt.Errorf("%w: channel mismatch", ErrTokenInvalid)
	}
	if !IsKnownAgent(claims.Agent) {
		return fmt.Errorf("%w: unknown agent %q", ErrTokenInvalid, claims.Agent)
	}
	if expected.URLAgent != "" && claims.Agent != expected.URLAgent {
		return fmt.Errorf("%w: agent mismatch (%s != %s)", ErrTokenInvalid, claims.Agent, expected.URLAgent)
	}
	if len(expected.AllowedOps) > 0 && !slices.Contains(expected.AllowedOps, claims.Op) {
		return fmt.Errorf("%w: operation mismatch", ErrTokenInvalid)
	}
	if expected.ArgsHash != "" && !hmac.Equal([]byte(claims.ArgsHash), []byte(expected.ArgsHash)) {
		return fmt.Errorf("%w: arguments hash mismatch", ErrTokenInvalid)
	}
	if len(claims.SID) > MaxHostIDLength || len(claims.Turn) > MaxHostIDLength || len(claims.CallID) > MaxHostIDLength {
		return fmt.Errorf("%w: host identifier too long", ErrTokenInvalid)
	}
	if claims.JTI == "" || len(claims.JTI) > 128 {
		return fmt.Errorf("%w: invalid jti", ErrTokenInvalid)
	}
	nowUnix := now.Unix()
	if claims.IAT <= 0 || claims.EXP <= claims.IAT || claims.EXP-claims.IAT > 300 {
		return fmt.Errorf("%w: invalid token lifetime", ErrTokenInvalid)
	}
	if claims.IAT > nowUnix+5 {
		return fmt.Errorf("%w: token issued in the future", ErrTokenInvalid)
	}
	if nowUnix > claims.EXP {
		return fmt.Errorf("%w: token expired", ErrTokenInvalid)
	}
	if !claims.Ambiguous {
		if strings.TrimSpace(claims.Cwd) == "" || !filepath.IsAbs(claims.Cwd) {
			return fmt.Errorf("%w: invalid cwd", ErrTokenInvalid)
		}
	}
	return nil
}

// CanonicalArgsHashJSON returns the canonical hash and the current channel's
// token, if present. Empty input and JSON null are treated as an empty object.
func CanonicalArgsHashJSON(raw []byte, channelField string) (hash string, tokenVal string, hasField bool, err error) {
	obj, err := decodeArgsObject(raw)
	if err != nil {
		return "", "", false, err
	}
	return hashScopedArgs(obj, channelField, "")
}

// StripAntigravityToolSummary removes the host's top-level UI annotation.
// Nested keys inside invoke_tool.arguments belong to the upstream tool.
func StripAntigravityToolSummary(args map[string]any) bool {
	const field = "toolSummary"
	_, found := args[field]
	delete(args, field)
	return found
}

// VerifyAndStripArgs prepares MCP arguments for scope verification and strict
// decoding. The agent is the expected host on the MCP endpoint and is checked
// independently against the signed claims.
func VerifyAndStripArgs(raw []byte, channelField, agent string) (hash string, tokenVal string, hasField bool, clean []byte, err error) {
	obj, err := decodeArgsObject(raw)
	if err != nil {
		return "", "", false, nil, err
	}
	changed := agent == "antigravity" && StripAntigravityToolSummary(obj)
	hash, tokenVal, hasField, err = hashScopedArgs(obj, channelField, agent)
	if err != nil {
		return "", "", hasField, nil, err
	}
	if obj == nil {
		return hash, tokenVal, hasField, []byte("{}"), nil
	}

	for k := range obj {
		if argbind.IsReservedContextField(k) {
			delete(obj, k)
			changed = true
		}
	}
	if !changed {
		return hash, tokenVal, hasField, raw, nil
	}

	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(obj); err != nil {
		return "", "", hasField, nil, err
	}
	return hash, tokenVal, hasField, bytes.TrimSuffix(buf.Bytes(), []byte{'\n'}), nil
}

func decodeArgsObject(raw []byte) (map[string]any, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return nil, nil
	}
	dec := json.NewDecoder(bytes.NewReader(trimmed))
	dec.UseNumber()
	var parsed any
	if err := dec.Decode(&parsed); err != nil {
		return nil, fmt.Errorf("decode tool arguments: %w", err)
	}
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, errors.New("trailing JSON in tool arguments")
	}
	obj, ok := parsed.(map[string]any)
	if !ok {
		return nil, errors.New("tool arguments must be a JSON object")
	}
	return obj, nil
}

func hashScopedArgs(obj map[string]any, channelField, agent string) (hash, tokenVal string, hasField bool, err error) {
	if channelField != "" {
		if rawCtx, exists := obj[channelField]; exists {
			hasField = true
			s, ok := rawCtx.(string)
			if !ok || strings.TrimSpace(s) == "" {
				return "", "", true, fmt.Errorf("%w: %s must be a non-empty string", ErrTokenInvalid, channelField)
			}
			tokenVal = s
		}
	}
	hash, err = ScopeArgsHash(obj, channelField, agent)
	return hash, tokenVal, hasField, err
}

// ScopeArgsHash is shared by hook signing and workspace verification.
// Antigravity can re-encode JSON numbers between its hook and MCP transport.
func ScopeArgsHash(args map[string]any, channelField, agent string) (string, error) {
	if agent == "antigravity" {
		return argbind.ExactArgsHash(args, channelField)
	}
	return argbind.CanonicalArgsHash(args, channelField)
}

// DefaultDataDir returns ~/.<slug>/data for the compiled build channel.
func DefaultDataDir() (string, error) {
	home, err := resolveHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, "."+buildinfo.Current().Slug, "data"), nil
}

// ResolveDataDir resolves the Gateway data directory in order:
// 1. explicit (--data)
// 2. channel-specific env var (GATEWAY_DEV_DATA_DIR / GATEWAY_DATA_DIR)
// 3. GATEWAY_DATA_DIR
// 4. ~/.<slug>/data
func ResolveDataDir(explicit string) (string, error) {
	if trimmed := strings.TrimSpace(explicit); trimmed != "" {
		return filepath.Abs(trimmed)
	}
	if fromChEnv := strings.TrimSpace(os.Getenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"))); fromChEnv != "" {
		return filepath.Abs(fromChEnv)
	}
	if fromEnv := strings.TrimSpace(os.Getenv("GATEWAY_DATA_DIR")); fromEnv != "" {
		return filepath.Abs(fromEnv)
	}
	return DefaultDataDir()
}

func ScopeKeyPath(dataDir string) string {
	return filepath.Join(dataDir, ScopeKeyFile)
}

// EnsureScopeKey loads or initializes the private 32-byte HMAC scope.key in dataDir.
func EnsureScopeKey(dataDir string) ([]byte, error) {
	if strings.TrimSpace(dataDir) == "" {
		return nil, errors.New("empty dataDir for scope.key")
	}
	if err := os.MkdirAll(dataDir, 0700); err != nil {
		return nil, fmt.Errorf("create dataDir: %w", err)
	}
	keyPath := ScopeKeyPath(dataDir)
	if key, err := readExistingScopeKey(keyPath); err == nil {
		return key, nil
	} else if !errors.Is(err, ErrScopeKeyMissing) {
		return nil, err
	}

	secret := make([]byte, ScopeKeyLength)
	if _, err := rand.Read(secret); err != nil {
		return nil, fmt.Errorf("generate scope.key: %w", err)
	}

	if err := createScopeKeyFile(keyPath, secret); err != nil {
		if errors.Is(err, os.ErrExist) {
			return readExistingScopeKey(keyPath)
		}
		return nil, fmt.Errorf("create scope.key: %w", err)
	}
	return secret, nil
}

// LoadScopeKey loads the 32-byte HMAC key from the resolved dataDir. When neither
// explicit nor GATEWAY_DATA_DIR is set and ~/.<slug>/data/scope.key is absent,
// it also checks <UserConfigDir>/<slug>/scope.key so desktop launches using OS
// config directories work out-of-the-box.
func LoadScopeKey(explicitDataDir string) ([]byte, error) {
	hasExplicit := strings.TrimSpace(explicitDataDir) != "" ||
		strings.TrimSpace(os.Getenv(buildinfo.EnvironmentKey("GATEWAY_DATA_DIR"))) != "" ||
		strings.TrimSpace(os.Getenv("GATEWAY_DATA_DIR")) != ""

	dir, err := ResolveDataDir(explicitDataDir)
	if err != nil {
		return nil, err
	}
	key, err := readExistingScopeKey(ScopeKeyPath(dir))
	if err == nil || hasExplicit || !errors.Is(err, ErrScopeKeyMissing) {
		return key, err
	}

	if cfgDir, cfgErr := os.UserConfigDir(); cfgErr == nil && cfgDir != "" {
		alt := ScopeKeyPath(filepath.Join(cfgDir, buildinfo.Current().Slug))
		if altKey, altErr := readExistingScopeKey(alt); altErr == nil {
			return altKey, nil
		}
	}
	return nil, ErrScopeKeyMissing
}

func readExistingScopeKey(keyPath string) ([]byte, error) {
	raw, err := readScopeKeyFile(keyPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, ErrScopeKeyMissing
		}
		return nil, fmt.Errorf("read scope.key: %w", err)
	}
	if len(raw) != ScopeKeyLength {
		return nil, fmt.Errorf("invalid scope.key size %d (expected %d)", len(raw), ScopeKeyLength)
	}
	return raw, nil
}

func resolveHomeDir() (string, error) {
	if runtime.GOOS != "windows" {
		if h := strings.TrimSpace(os.Getenv("HOME")); h != "" {
			return filepath.Clean(h), nil
		}
	}
	// UserHomeDir uses USERPROFILE on Windows. Git Bash may define HOME
	// using MSYS syntax (for example /c/Users/me), not a Windows path.
	h, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home directory: %w", err)
	}
	if strings.TrimSpace(h) == "" || runtime.GOOS == "windows" && !filepath.IsAbs(h) {
		return "", errors.New("resolve home directory: invalid home path")
	}
	return filepath.Clean(h), nil
}
