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

	"github.com/DengNaichen/mcp-gateway/cmd/mgw/tui"
	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
)

// errNotTerminal stops `mgw config` before it touches the terminal when
// stdin or stdout is a pipe or file.
var errNotTerminal = errors.New("config needs an interactive terminal on stdin and stdout; " +
	"run it directly in a terminal or over `ssh -t`, and use the JSON commands (list, search, schema, call, server, scope, model) in scripts and pipes")

// tuiStreams are the terminal streams; tests replace them.
var tuiStreams = func() (in, out *os.File) { return os.Stdin, os.Stdout }

// configTUI runs the terminal configuration UI against c.endpoint.
func (c *command) configTUI(args []string) error {
	name := commandName()
	usage := "usage: " + name + " [global flags] config [-theme auto|dark|light] [-no-color]"
	fs := flag.NewFlagSet(name+" config", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	theme := fs.String("theme", "auto", "Palette: auto, dark or light (or $GATEWAY_TUI_THEME)")
	noColor := fs.Bool("no-color", false, "Disable colors (also NO_COLOR)")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("%s: %w", usage, err)
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("%s: unexpected %q", usage, fs.Arg(0))
	}
	switch strings.ToLower(*theme) {
	case "auto", "dark", "light":
	default:
		return fmt.Errorf("-theme must be auto, dark or light, not %q", *theme)
	}
	in, out := tuiStreams()
	if !terminal(in) || !terminal(out) {
		return fmt.Errorf("%s %w", name, errNotTerminal)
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

	client := apiclient.New(c.endpoint)
	// OSC 52 goes to stderr when it is the terminal, so it never interleaves
	// with a frame being written to stdout.
	var clipboard io.Writer = out
	if terminal(os.Stderr) {
		clipboard = os.Stderr
	}
	return tui.Run(ctx, tui.NewAPI(client), in, out, tui.NewTheme(renderer, dark, mono), tui.Options{
		DisplayURL: c.endpoint,
		Getenv:     os.Getenv,
		Clipboard:  clipboard,
	})
}
