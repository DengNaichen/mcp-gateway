package maintenance

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/DengNaichen/mcp-gateway/internal/jsonutil"
	"github.com/DengNaichen/mcp-gateway/internal/maintenance/sandbox"
	"github.com/DengNaichen/mcp-gateway/internal/secrets"
)

var branchName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]*$`)

var gitSHA = regexp.MustCompile(`^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$`)

func validateRepository(r RepositorySource) error {
	if r.URL == "" || len(r.Files) == 0 || len(r.Files) > 32 {
		return invalid("仓库来源需要 URL 或绝对本地路径，以及至少一个文件（最多 32 个）")
	}
	if err := validateRepositoryURL(r.URL); err != nil {
		return err
	}
	if err := validateRepositoryRef(r.Ref); err != nil {
		return err
	}
	if err := validateRepositoryFiles(r.Files); err != nil {
		return err
	}
	if r.EventsEnabled && (r.Project == "" || !secrets.ValidEnvName(r.WebhookSecretEnv)) {
		return invalid("开启仓库事件需要 project 和 webhook 密钥环境变量名称")
	}
	return nil
}

func validateRepositoryURL(rawURL string) error {
	if filepath.IsAbs(rawURL) {
		return nil
	}
	u, err := url.Parse(rawURL)
	if err != nil || (!strings.HasPrefix(rawURL, "ssh://") && !strings.HasPrefix(rawURL, "https://") && !strings.HasPrefix(rawURL, "http://")) {
		return invalid("仓库地址必须是绝对本地路径或 HTTP(S)/SSH URL")
	}
	if u.Host == "" || u.RawQuery != "" || u.Fragment != "" {
		return invalid("仓库地址无效")
	}
	if u.User != nil {
		if _, set := u.User.Password(); set || u.Scheme != "ssh" {
			return invalid("Git 凭据请通过本机 credential helper / SSH 配置提供")
		}
	}
	return nil
}

func validateRepositoryRef(ref string) error {
	if !branchName.MatchString(ref) || strings.Contains(ref, "..") || strings.Contains(ref, "//") || strings.HasSuffix(ref, ".") || strings.HasSuffix(ref, "/") || strings.Contains(ref, ".lock") {
		return invalid("仓库 ref 必须是有效分支名或 commit SHA")
	}
	return nil
}

func validateRepositoryFiles(files []string) error {
	for _, file := range files {
		if file == "" || filepath.IsAbs(file) || filepath.ToSlash(filepath.Clean(file)) != file || file == ".." || strings.HasPrefix(file, "../") || strings.ContainsAny(file, "\x00\n\r") {
			return invalid("仓库文件必须是不含 .. 的相对路径")
		}
	}
	return nil
}
func (m *Maintainer) repositoryDocuments(ctx context.Context, r *MaintenanceRun) ([]sourceDocument, error) {
	source := r.Source.Repository
	if source == nil {
		return nil, nil
	}
	dir, err := filepath.Abs(filepath.Join(m.dir, "maintenance", "repositories", jsonutil.MustDigest(source.URL)[:24]))
	if err != nil {
		return nil, fmt.Errorf("resolve repository cache: %w", err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		return nil, fmt.Errorf("create repository cache: %w", err)
	}
	base := []string{"-c", "core.hooksPath=/dev/null", "-c", "protocol.ext.allow=never", "-c", "protocol.file.allow=always"}
	git := func(args ...string) ([]byte, error) {
		return sandbox.RunCommand(ctx, sandbox.CommandOptions{
			Name:  "git",
			Args:  append(append([]string{}, base...), args...),
			Dir:   dir,
			Env:   map[string]string{"GIT_TERMINAL_PROMPT": "0"},
			Limit: 2 << 20,
		})
	}
	if _, err := os.Stat(filepath.Join(dir, "HEAD")); os.IsNotExist(err) {
		if _, err := git("init", "--bare", "--template=", dir); err != nil {
			return nil, fmt.Errorf("initialize repository cache: %w", err)
		}
	} else if err != nil {
		return nil, fmt.Errorf("inspect repository cache: %w", err)
	}
	if _, err := git("fetch", "--no-tags", "--no-recurse-submodules", "--depth=1", "--", source.URL, source.Ref); err != nil {
		return nil, fmt.Errorf("fetch configured repository ref (check Git credentials and branch): %w", err)
	}
	sha, err := git("rev-parse", "--verify", "FETCH_HEAD^{commit}")
	if err != nil {
		return nil, fmt.Errorf("resolve fetched commit: %w", err)
	}
	commit := strings.TrimSpace(string(sha))
	if !gitSHA.MatchString(commit) {
		return nil, invalid("Git 返回了无效 commit ID")
	}
	r.Provenance.Repository = source.URL
	r.Provenance.Ref = source.Ref
	r.Provenance.Commit = commit
	docs := []sourceDocument{}
	for _, name := range source.Files {
		content, err := git("show", commit+":"+name)
		if err != nil {
			return nil, fmt.Errorf("read repository file %s: %w", name, err)
		}
		docs = append(docs, sourceDocument{Name: "repository:" + name, Content: string(content)})
	}
	return docs, nil
}
