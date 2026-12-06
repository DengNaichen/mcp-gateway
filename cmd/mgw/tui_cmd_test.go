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
	err = runWithArgs([]string{"-url", "http://127.0.0.1:1", "config", "-theme", "dark"}, &stdout)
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
	out, stderr, code := execGatewayctl(t, []string{"config"})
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
	for _, args := range [][]string{{"config", "-theme", "neon"}, {"config", "extra"}, {"config", "-bogus"}, {"config", "-url", "http://127.0.0.1:1"}} {
		if err := runWithArgs(args, io.Discard); err == nil || errors.Is(err, errNotTerminal) {
			t.Fatalf("%v: err = %v, want a usage error before the terminal check", args, err)
		}
	}
}
