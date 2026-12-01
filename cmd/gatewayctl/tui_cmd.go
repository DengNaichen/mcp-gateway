package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"syscall"

	"github.com/charmbracelet/lipgloss"
	"github.com/muesli/termenv"

	"gatewaylab/cmd/gatewayctl/tui"
	"gatewaylab/internal/apiclient"
)

const tuiUsage = "usage: gatewayctl [global flags] tui [-theme auto|dark|light] [-no-color]"

// errNotTerminal stops `gatewayctl tui` before it touches the terminal when
// stdin or stdout is a pipe or file.
var errNotTerminal = errors.New("gatewayctl tui needs an interactive terminal on stdin and stdout; " +
	"run it directly in a terminal or over `ssh -t`, and use the JSON commands (list, search, schema, call) in scripts and pipes")

// tuiStreams are the terminal streams; tests replace them.
var tuiStreams = func() (in, out *os.File) { return os.Stdin, os.Stdout }

// tui runs the terminal control plane against c.endpoint. tokenSource is the
// global -token flag; the token is resolved like a management command's, and
// only after the terminal check so a pipe is never read.
func (c *command) tui(args []string, tokenSource string) error {
	fs := flag.NewFlagSet("gatewayctl tui", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	theme := fs.String("theme", "auto", "Palette: auto, dark or light (or $GATEWAY_TUI_THEME)")
	noColor := fs.Bool("no-color", false, "Disable colors (also NO_COLOR)")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%s: %w", tuiUsage, err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%s: unexpected %q", tuiUsage, fs.Arg(0))
	}
	switch strings.ToLower(*theme) {
	case "auto", "dark", "light":
	default:
		return fmt.Errorf("-theme must be auto, dark or light, not %q", *theme)
	}
	in, out := tuiStreams()
	if !terminal(in) || !terminal(out) {
		return errNotTerminal
	}
	token, err := c.token("tui", tokenSource)
	if err != nil {
		return err
	}

	// One owner for SIGINT and SIGTERM from here on: the auto-theme probe
	// changes termios, and a signal during it must not kill the process
	// before the probe restores them. Bubble Tea installs no handler of its
	// own; cancelling ctx ends it.
	ctx, stop := signal.NotifyContext(c.ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	dark, mono := tui.ResolveTheme(tui.ThemeOptions{Mode: *theme, NoColor: *noColor, Getenv: os.Getenv, Output: out})
	if ctx.Err() != nil {
		return nil
	}
	renderer := lipgloss.NewRenderer(out)
	// Bubbles widgets style through the default renderer: it must never query
	// the terminal background on its own, and must honor -no-color too.
	lipgloss.SetHasDarkBackground(dark)
	if mono {
		lipgloss.SetColorProfile(termenv.Ascii)
	}

	client := apiclient.New(c.endpoint, apiclient.WithToken(token))
	// OSC 52 goes to stderr when it is the terminal, so it never interleaves
	// with a frame being written to stdout.
	var clipboard io.Writer = out
	if terminal(os.Stderr) {
		clipboard = os.Stderr
	}
	err = tui.Run(ctx, tui.NewAPI(client, token), in, out, tui.NewTheme(renderer, dark, mono), tui.Options{
		DisplayURL: c.endpoint,
		Getenv:     os.Getenv,
		Clipboard:  clipboard,
	})
	return privateError(err, token)
}
