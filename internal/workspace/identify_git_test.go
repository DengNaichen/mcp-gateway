package workspace

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"
)

func isolateIdentifyGitConfig(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
}

func TestIdentifyGitFilesRemotePrecedence(t *testing.T) {
	isolateIdentifyGitConfig(t)
	root, err := ResolvePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, root, "init", "-b", "Main")
	runGit(t, root, "commit", "--allow-empty", "-m", "init")
	for _, name := range []string{"origin", "tracking", "global", "push", "other"} {
		runGit(t, root, "remote", "add", name, "ssh://git@Example.com/Org/"+name+".git")
	}
	runGit(t, root, "config", "branch.Main.remote", "tracking")
	runGit(t, root, "config", "branch.Main.pushRemote", "push")
	runGit(t, root, "config", "remote.pushDefault", "global")
	runGit(t, root, "config", "--add", "remote.push.url", "https://example.com/Org/second.git")
	runGit(t, root, "config", "branch.Linked.pushRemote", "other")

	linked := filepath.Join(t.TempDir(), "linked")
	runGit(t, root, "worktree", "add", "-b", "Linked", linked)
	bare := filepath.Join(t.TempDir(), "bare.git")
	runGit(t, root, "clone", "--bare", root, bare)
	runGit(t, bare, "remote", "set-url", "origin", "https://example.com/Org/origin.git")

	parent := t.TempDir()
	runGit(t, parent, "init", "-b", "main")
	runGit(t, parent, "-c", "protocol.file.allow=always", "submodule", "add", root, "sub")
	submodule := filepath.Join(parent, "sub")
	runGit(t, submodule, "remote", "set-url", "origin", "https://example.com/Org/origin.git")

	check := func(dir, remote string) {
		t.Helper()
		dir, err := ResolvePath(dir)
		if err != nil {
			t.Fatal(err)
		}
		want := probeWorkspaceWithGit(t.Context(), dir)
		if want.Kind != KindGit || want.RemoteHint != "example.com/Org/"+remote {
			t.Fatalf("Git reference for %s = %+v, want remote %s", dir, want, remote)
		}
		t.Run(filepath.Base(dir)+"_"+remote, func(t *testing.T) {
			t.Setenv("PATH", t.TempDir()) // The expected result requires a zero-process probe.
			ClearCache()
			got, err := Identify(t.Context(), dir)
			if err != nil || got != want {
				t.Fatalf("Identify = %+v, %v, want %+v", got, err, want)
			}
		})
	}

	check(root, "push")
	check(linked, "other")
	check(bare, "origin")
	check(submodule, "origin")

	runGit(t, root, "config", "branch.Main.pushRemote", "missing")
	check(root, "origin")
	runGit(t, root, "config", "--unset", "branch.Main.pushRemote")
	check(root, "global")
	runGit(t, root, "config", "--unset", "remote.pushDefault")
	check(root, "tracking")

	runGit(t, root, "checkout", "--detach")
	check(root, "origin")
	runGit(t, root, "config", "remote.pushDefault", "global")
	check(root, "global")
}

func TestIdentifyGitConditionalConfigRefresh(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Git process counter uses a POSIX shell")
	}
	isolateIdentifyGitConfig(t)
	dir := t.TempDir()
	runGit(t, dir, "init", "-b", "main")
	runGit(t, dir, "remote", "add", "origin", "alias:Org/Repo.git")
	include := filepath.Join(t.TempDir(), "included")
	runGit(t, dir, "config", "--file", include, "url.https://Example.com/.insteadOf", "alias:")
	runGit(t, dir, "config", "includeIf.onbranch:main.path", include)

	git, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	log := filepath.Join(t.TempDir(), "git.log")
	t.Setenv("IDENTIFY_TEST_GIT", git)
	t.Setenv("IDENTIFY_TEST_LOG", log)
	t.Setenv("PATH", bin+string(os.PathListSeparator)+os.Getenv("PATH"))
	if err := os.WriteFile(filepath.Join(bin, "git"), []byte("#!/bin/sh\nprintf 'x\\n' >> \"$IDENTIFY_TEST_LOG\"\nexec \"$IDENTIFY_TEST_GIT\" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}

	ClearCache()
	now := time.Now()
	identifyCacheMu.Lock()
	oldNow := identifyNow
	identifyNow = func() time.Time { return now }
	identifyCacheMu.Unlock()
	t.Cleanup(func() {
		identifyCacheMu.Lock()
		identifyNow = oldNow
		identifyCacheMu.Unlock()
		ClearCache()
	})

	want, err := Identify(t.Context(), dir)
	if err != nil || want.RemoteHint != "example.com/Org/Repo" {
		t.Fatalf("conditional Git config produced %+v, %v", want, err)
	}
	readLog := func() string {
		t.Helper()
		raw, err := os.ReadFile(log)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	initial := readLog()
	identifyCacheMu.Lock()
	now = now.Add(identifyCacheTTL)
	identifyCacheMu.Unlock()

	var wg sync.WaitGroup
	start := make(chan struct{})
	for range 32 {
		wg.Go(func() {
			<-start
			got, err := Identify(t.Context(), dir)
			if err != nil || got != want {
				t.Errorf("concurrent Identify = %+v, %v, want %+v", got, err, want)
			}
		})
	}
	close(start)
	wg.Wait()
	if got := readLog(); got != initial+initial {
		t.Errorf("expected one Git refresh, got %d subprocesses after expiry, want %d", (len(got)-len(initial))/2, len(initial)/2)
	}
}

func BenchmarkIdentify(b *testing.B) {
	repo := b.TempDir()
	worktree := filepath.Join(b.TempDir(), "linked")
	runGit(b, repo, "init", "-b", "main")
	runGit(b, repo, "remote", "add", "origin", "https://github.com/example/fixture.git")
	runGit(b, repo, "commit", "--allow-empty", "-m", "init")
	runGit(b, repo, "worktree", "add", "-b", "feature", worktree)
	for _, tc := range []struct{ name, dir string }{{"repo", repo}, {"linked", worktree}} {
		b.Run(tc.name, func(b *testing.B) {
			b.ReportAllocs()
			for b.Loop() {
				ClearCache()
				info, err := Identify(b.Context(), tc.dir)
				if err != nil || info.Kind != KindGit || info.RemoteHint != "github.com/example/fixture" {
					b.Fatalf("Identify = %+v, %v", info, err)
				}
			}
		})
	}
}

func TestIdentifyGitFileResolvesSymlinkBeforeParent(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("test requires POSIX symlink and parent path resolution")
	}
	isolateIdentifyGitConfig(t)
	root, err := ResolvePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	base, err := ResolvePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(base, "physical", "child"), 0700); err != nil {
		t.Fatal(err)
	}
	gitDir := filepath.Join(base, "physical", "admin")
	runGit(t, root, "init", "--separate-git-dir", gitDir)
	link := filepath.Join(base, "link")
	if err := os.Symlink(filepath.Join(base, "physical", "child"), link); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git"), []byte("gitdir: "+link+"/../admin\n"), 0600); err != nil {
		t.Fatal(err)
	}
	want := probeWorkspaceWithGit(t.Context(), root)
	if want.Kind != KindGit || want.CommonDir != gitDir {
		t.Fatalf("Git reference = %+v, want common dir %s", want, gitDir)
	}
	t.Setenv("PATH", t.TempDir())
	ClearCache()
	if got, err := Identify(t.Context(), root); err != nil || got != want {
		t.Fatalf("Identify = %+v, %v, want %+v", got, err, want)
	}
}

func TestIdentifyBareRespectsProtectedConfig(t *testing.T) {
	isolateIdentifyGitConfig(t)
	dir, err := ResolvePath(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	runGit(t, dir, "init", "--bare", "-b", "main")
	runGit(t, dir, "config", "safe.bareRepository", "all")
	runGit(t, dir, "config", "--global", "safe.bareRepository", "explicit")
	want := probeWorkspaceWithGit(t.Context(), dir)
	ClearCache()
	if got, err := Identify(t.Context(), dir); err != nil || got != want {
		t.Fatalf("Identify = %+v, %v, want %+v", got, err, want)
	}
}
