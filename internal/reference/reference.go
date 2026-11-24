package reference

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

const (
	MaxDocs          = 2000
	MaxDocBytes      = 1 << 20
	MaxSnapshotBytes = 16 << 20
)

type Pack struct {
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

type DocInput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

type Doc struct {
	PackID, RelPath, Title, SHA256, Content string
}

type DocMeta struct {
	RelPath, Title, SHA256 string
}

// NormalizePath validates a slash-separated Markdown path. Callers normalize
// Unicode to NFC at the boundary before passing it here.
func NormalizePath(raw string) (string, error) {
	if isDriveAbsolute(raw) || len(raw) > 512 || !utf8.ValidString(raw) || strings.ContainsRune(raw, '\\') || strings.ContainsFunc(raw, unicode.IsControl) {
		return "", fmt.Errorf("invalid Markdown path")
	}
	segments := strings.Split(raw, "/")
	if len(segments) > 16 || slices.ContainsFunc(segments, func(s string) bool { return s == "" || s[0] == '.' }) {
		return "", fmt.Errorf("invalid Markdown path")
	}
	switch strings.ToLower(path.Ext(raw)) {
	case ".md", ".markdown":
		return raw, nil
	default:
		return "", fmt.Errorf("path must end in .md or .markdown")
	}
}

func isDriveAbsolute(raw string) bool {
	if len(raw) < 3 || raw[1:3] != ":/" {
		return false
	}
	letter := raw[0] | ' '
	return letter >= 'a' && letter <= 'z'
}

var secretPatterns = []struct {
	name    string
	pattern *regexp.Regexp
}{
	{"github_token", regexp.MustCompile(`(?:gh[pousr]_|github_pat_)[A-Za-z0-9_]{16,}`)},
	{"model_token", regexp.MustCompile(`sk-(?:ant-)?[A-Za-z0-9_-]{20,}`)},
	{"aws_access_key", regexp.MustCompile(`(?:AKIA|ASIA)[0-9A-Z]{16}`)},
	{"google_api_key", regexp.MustCompile(`AIza[0-9A-Za-z_-]{35}`)},
	{"slack_token", regexp.MustCompile(`xox[baprs]-[A-Za-z0-9-]{10,}`)},
	{"private_key", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`)},
}

// secretMatch returns a rule and byte position without returning matched text.
func secretMatch(text string, knownSecrets []string) (string, int) {
	for _, secret := range knownSecrets {
		if len(secret) >= 8 {
			if offset := strings.Index(text, secret); offset >= 0 {
				return "known_secret", offset
			}
		}
	}
	for _, rule := range secretPatterns {
		if match := rule.pattern.FindStringIndex(text); match != nil {
			return rule.name, match[0]
		}
	}
	return "", 0
}

func ValidateSnapshot(files []DocInput, knownSecrets []string) ([]Doc, string, error) {
	if len(files) > MaxDocs {
		return nil, "", fmt.Errorf("snapshot exceeds %d documents", MaxDocs)
	}
	docs := make([]Doc, 0, len(files))
	seen := make(map[string]bool, len(files))
	total := 0
	for _, file := range files {
		rel, err := NormalizePath(file.Path)
		if err != nil {
			return nil, "", err
		}
		if rule, _ := secretMatch(rel, knownSecrets); rule != "" {
			return nil, "", fmt.Errorf("[redacted path]:1: secret detected (%s)", rule)
		}
		if seen[rel] {
			return nil, "", fmt.Errorf("%s: duplicate path", rel)
		}
		seen[rel] = true
		if len(file.Content) > MaxDocBytes {
			return nil, "", fmt.Errorf("%s: document exceeds 1 MiB", rel)
		}
		total += len(file.Content)
		if total > MaxSnapshotBytes {
			return nil, "", fmt.Errorf("snapshot exceeds 16 MiB")
		}
		if !utf8.ValidString(file.Content) {
			return nil, "", fmt.Errorf("%s: document must be valid UTF-8", rel)
		}
		if rule, offset := secretMatch(file.Content, knownSecrets); rule != "" {
			return nil, "", fmt.Errorf("%s:%d: secret detected (%s)", rel, 1+strings.Count(file.Content[:offset], "\n"), rule)
		}
		docs = append(docs, Doc{RelPath: rel, Title: title(rel, file.Content), SHA256: Digest(file.Content), Content: file.Content})
	}

	slices.SortFunc(docs, func(a, b Doc) int { return strings.Compare(a.RelPath, b.RelPath) })
	hash := sha256.New()
	for _, doc := range docs {
		// Valid paths cannot contain NUL or a newline.
		hash.Write([]byte(doc.RelPath + "\x00" + doc.SHA256 + "\n"))
	}
	return docs, hex.EncodeToString(hash.Sum(nil)), nil
}

func Digest(content string) string {
	sum := sha256.Sum256([]byte(content))
	return hex.EncodeToString(sum[:])
}

func title(rel, content string) string {
	lines := strings.SplitSeq(strings.TrimPrefix(content, "\uFEFF"), "\n")
	if first, rest, ok := strings.Cut(strings.TrimPrefix(content, "\uFEFF"), "\n"); ok && strings.TrimSpace(first) == "---" {
		var frontmatterTitle string
		for line := range strings.SplitSeq(rest, "\n") {
			if trimmed := strings.TrimSpace(line); trimmed == "---" || trimmed == "..." {
				if frontmatterTitle != "" {
					return frontmatterTitle
				}
				break
			}
			if value, ok := strings.CutPrefix(line, "title:"); ok {
				frontmatterTitle = scalarTitle(strings.TrimSpace(value))
			}
		}
	}
	for line := range lines {
		if heading, ok := strings.CutPrefix(line, "# "); ok && strings.TrimSpace(heading) != "" {
			return strings.TrimSpace(heading)
		}
	}
	base := path.Base(rel)
	return strings.TrimSuffix(base, path.Ext(base))
}

var quotedTitle = regexp.MustCompile(`^("(?:[^"\\]|\\.)*"|'(?:[^']|'')*')(?:[ \t]+#.*)?$`)

// scalarTitle reads the common single-line YAML title forms.
func scalarTitle(value string) string {
	if match := quotedTitle.FindStringSubmatch(value); match != nil {
		quoted := match[1]
		if quoted[0] == '\'' {
			return strings.TrimSpace(strings.ReplaceAll(quoted[1:len(quoted)-1], "''", "'"))
		}
		if unquoted, err := strconv.Unquote(quoted); err == nil {
			return strings.TrimSpace(unquoted)
		}
	}
	value, _, _ = strings.Cut(value, " #")
	if strings.HasPrefix(value, "#") {
		return ""
	}
	return strings.TrimSpace(value)
}

func EntryPath(metas []DocMeta) (string, bool) {
	for _, candidate := range []string{"index.md", "README.md"} {
		if slices.ContainsFunc(metas, func(doc DocMeta) bool { return doc.RelPath == candidate }) {
			return candidate, true
		}
	}
	return "", false
}

func RenderIndex(pack Pack, metas []DocMeta) string {
	var out strings.Builder
	fmt.Fprintf(&out, "# %s\n\n", markdownLabel(pack.Name))
	ordered := slices.Clone(metas)
	slices.SortFunc(ordered, func(a, b DocMeta) int { return strings.Compare(a.RelPath, b.RelPath) })
	for _, doc := range ordered {
		// Escape colons to keep the link relative without a leading dot segment.
		link := url.URL{Path: doc.RelPath}
		rel := strings.NewReplacer("(", "%28", ")", "%29", ":", "%3A").Replace(link.EscapedPath())
		fmt.Fprintf(&out, "- [%s](%s) — %s\n", markdownLabel(doc.Title), rel, markdownLabel(doc.RelPath))
	}
	return out.String()
}

func RenderPackList(packs []Pack) string {
	if len(packs) == 0 {
		return "No reference packs available.\n"
	}
	var text strings.Builder
	for _, pack := range packs {
		fmt.Fprintf(&text, "- **%s** — %s (%d documents)\n", pack.ID, markdownLabel(pack.Name), pack.DocCount)
	}
	return text.String()
}

func markdownLabel(text string) string {
	return strings.NewReplacer("\\", "\\\\", "[", "\\[", "]", "\\]", "<", "&lt;", ">", "&gt;", "\r", " ", "\n", " ").Replace(text)
}

type ScopeMode uint8

const (
	Scoped ScopeMode = iota
	Bypass
)

func Visible(pack Pack, principalRefs []string, shared bool, mode ScopeMode, repoID string) bool {
	return pack.Enabled &&
		(!shared || slices.Contains(principalRefs, "*") || slices.Contains(principalRefs, pack.ID)) &&
		(mode == Bypass || slices.Contains(pack.Repos, "*") || repoID != "" && slices.Contains(pack.Repos, repoID))
}
