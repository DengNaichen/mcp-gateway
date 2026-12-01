package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"strings"
	"testing"
)

// TestTUIRefusesPipesBeforeTouchingTheTerminal runs the real command with
// stdin and stdout on pipes: it must fail with an actionable message and
// write nothing, in particular no alternate-screen switch.
func TestTUIRefusesPipesBeforeTouchingTheTerminal(t *testing.T) {
	inR, inW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	orig := tuiStreams
	tuiStreams = func() (*os.File, *os.File) { return inR, outW }
	t.Cleanup(func() { tuiStreams = orig })

	var stdout bytes.Buffer
	// -token - would read stdin; the terminal check must come first.
	err = runWithArgs([]string{"-url", "http://127.0.0.1:1", "-token", "-", "tui", "-theme", "dark"}, &stdout)
	if !errors.Is(err, errNotTerminal) {
		t.Fatalf("err = %v, want errNotTerminal", err)
	}
	if !strings.Contains(err.Error(), "interactive terminal") || !strings.Contains(err.Error(), "ssh -t") {
		t.Fatalf("message is not actionable: %v", err)
	}
	_ = inW.Close()
	_ = outW.Close()
	written, _ := io.ReadAll(outR)
	if len(written) != 0 || stdout.Len() != 0 {
		t.Fatalf("wrote %q before refusing", written)
	}
}

func TestTUISubprocessExitsWithStatusOne(t *testing.T) {
	out, stderr, code := execGatewayctl(t, []string{"tui"})
	if code != 1 {
		t.Fatalf("exit code %d, want 1 (stderr %q)", code, stderr)
	}
	if len(out) != 0 || strings.Contains(stderr, "\x1b[?1049h") {
		t.Fatalf("terminal was touched: stdout %q stderr %q", out, stderr)
	}
	if !strings.Contains(stderr, "needs an interactive terminal") {
		t.Fatalf("stderr = %q", stderr)
	}
}

func TestTUIFlagValidation(t *testing.T) {
	// -url and -token are global flags; a subcommand -token never takes a raw secret.
	for _, args := range [][]string{{"tui", "-theme", "neon"}, {"tui", "extra"}, {"tui", "-bogus"}, {"tui", "-token", "s3cret"}, {"tui", "-url", "http://127.0.0.1:1"}} {
		if err := runWithArgs(args, io.Discard); err == nil || errors.Is(err, errNotTerminal) {
			t.Fatalf("%v: err = %v, want a usage error before the terminal check", args, err)
		}
	}
}

func TestTUIUsesManagementTokenDefaults(t *testing.T) {
	t.Setenv("GATEWAY_TOKEN", "")
	t.Setenv("GATEWAY_DEV_ADMIN_TOKEN", "")
	t.Setenv("GATEWAY_ADMIN_TOKEN", "admin")
	if got := defaultToken("tui"); got != "admin" {
		t.Fatalf("defaultToken(tui) = %q, want the admin token", got)
	}
	t.Setenv("GATEWAY_TOKEN", "shared")
	if got := defaultToken("tui"); got != "shared" {
		t.Fatalf("defaultToken(tui) = %q, want GATEWAY_TOKEN first", got)
	}
}
