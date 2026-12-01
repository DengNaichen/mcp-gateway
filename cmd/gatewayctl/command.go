package main

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"text/tabwriter"
	"unicode"

	"gatewaylab/internal/apiclient"
)

type command struct {
	ttyOutput        bool
	ctx              context.Context
	client           *apiclient.Client
	endpoint, format string
	stdin            io.Reader
	input            *bufio.Reader
	out, errOut      io.Writer
}

var commands = map[string]string{
	"list":        "List authorized services and tools",
	"search":      "Discover tools for an intent",
	"schema":      "Show a tool schema",
	"call":        "Invoke a tool: call <tool_id> [--approval <id>]",
	"exec":        "Run a controlled GitHub CLI command: exec [flags] [--] <gh arguments>",
	"plugin":      "status | check | install | update | remove | verify-prompt",
	"status":      "Show runtime health, authorization, readiness and approvals",
	"auth":        "status",
	"server":      "list | show | add | save | import-openapi | enable | disable | patch | sync | rm | cred list/set/unset | oauth login/clear",
	"tool":        "list | enable | disable | set | rm",
	"model":       "status | list | ping | add | set | use | rm",
	"scope":       "show | enforce | repo add/rm | grant | revoke | rule rm | snippet",
	"policy":      "list | add | rm | eval",
	"skill":       "list | save | rm",
	"approval":    "list | show | approve | deny",
	"events":      "list | show | follow",
	"traces":      "list | show",
	"maintenance": "status | run | show | artifact | cancel | publish | rollback",
}

func printHelp(w io.Writer, globals *flag.FlagSet, group string) error {
	if group != "" {
		usage, ok := commands[group]
		if !ok {
			return errors.New("unknown command (see --help)")
		}
		_, err := fmt.Fprintf(w, "%s  %s\n", group, usage)
		return err
	}
	if _, err := fmt.Fprintln(w, "Usage: gatewayctl [global flags] <command> [arguments]\n\nCommands"); err != nil {
		return err
	}
	keys := make([]string, 0, len(commands))
	for k := range commands {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		if _, err := fmt.Fprintf(w, "  %-13s %s\n", k, commands[k]); err != nil {
			return err
		}
	}
	if _, err := fmt.Fprintln(w, "\nGlobal flags"); err != nil {
		return err
	}
	globals.SetOutput(w)
	globals.PrintDefaults()
	return nil
}

var envName = regexp.MustCompile("^[A-Za-z_][A-Za-z0-9_]*$")

func (c *command) secret(env string, forceStdin bool) (string, error) {
	if env != "" && forceStdin {
		return "", errors.New("choose one secret source")
	}
	var s string
	switch {
	case env != "":
		if !envName.MatchString(env) {
			return "", errors.New("expected an environment variable name")
		}
		s = os.Getenv(env)
	default:
		line, err := c.privateLine("Secret: ")
		if err != nil && !(errors.Is(err, io.EOF) && len(line) > 0) {
			return "", errors.New("cannot read secret input")
		}
		s = line
	}
	if s = strings.TrimSpace(s); s == "" {
		return "", errors.New("empty secret input")
	}
	return s, nil
}

// privateLine preserves a pipe's buffered input between commands. For an
// interactive reader, save the terminal mode before changing echo and restore
// it on both normal completion and interrupt.
func (c *command) privateLine(prompt string) (string, error) {
	file, ok := c.stdin.(*os.File)
	if !ok {
		return c.input.ReadString('\n')
	}
	stat, err := file.Stat()
	if err != nil {
		return "", err
	}
	if stat.Mode()&os.ModeCharDevice == 0 {
		return c.input.ReadString('\n')
	}
	ctx, stop := signal.NotifyContext(c.ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	stty := func(arg string) ([]byte, error) {
		cmd := exec.Command("stty", arg)
		cmd.Stdin = file
		return cmd.Output()
	} // #nosec G204 -- terminal mode from stty -g
	saved, err := stty("-g")
	if err != nil {
		return "", errors.New("cannot inspect terminal input")
	}
	if _, err := stty("-echo"); err != nil {
		return "", errors.New("cannot mask terminal input")
	}
	defer func() { _, _ = stty(strings.TrimSpace(string(saved))); _, _ = fmt.Fprintln(c.errOut) }()
	if _, err := fmt.Fprint(c.errOut, prompt); err != nil {
		return "", err
	}
	line := exec.CommandContext(ctx, "head", "-n", "1")
	line.Stdin = file
	raw, err := line.Output()
	if err == nil && len(raw) == 0 {
		return "", io.EOF
	}
	return string(raw), err
}

func terminal(w any) bool {
	f, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := f.Stat()
	if err != nil || info.Mode()&os.ModeCharDevice == 0 {
		return false
	}
	cmd := exec.Command("stty", "-g")
	cmd.Stdin = f
	return cmd.Run() == nil
}
func (c *command) agentOutput(v any) error {
	if c.format == "table" {
		return c.render(v)
	}
	return writePrettyValueJSON(c.out, v)
}

func (c *command) tableMode() bool {
	return c.format == "table" || c.ttyOutput
}
func (c *command) render(v any) error {
	if !c.tableMode() {
		return writePrettyValueJSON(c.out, v)
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&value); err != nil {
		return err
	}
	w := tabwriter.NewWriter(c.out, 0, 4, 2, ' ', 0)
	if err := tableValue(w, value); err != nil {
		return err
	}
	return w.Flush()
}

func keys(m map[string]any) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}
func cell(v any) string {
	switch x := v.(type) {
	case nil:
		return "-"
	case string:
		return strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, strings.Join(strings.Fields(x), " "))
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}
func tableValue(w io.Writer, v any) error {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range keys(x) {
			switch field := x[k].(type) {
			case map[string]any, []any:
				if _, err := fmt.Fprintln(w, "\n"+strings.ToUpper(k)); err != nil {
					return err
				}
				if err := tableValue(w, field); err != nil {
					return err
				}
			default:
				if _, err := fmt.Fprintf(w, "%s\t%s\n", k, cell(field)); err != nil {
					return err
				}
			}
		}
	case []any:
		if len(x) == 0 {
			_, err := fmt.Fprintln(w, "(none)")
			return err
		}
		columns := map[string]any{}
		for _, row := range x {
			m, _ := row.(map[string]any)
			for k := range m {
				columns[k] = nil
			}
		}
		headers := keys(columns)
		if len(headers) > 0 {
			if _, err := fmt.Fprintln(w, strings.ToUpper(strings.Join(headers, "\t"))); err != nil {
				return err
			}
		}
		for _, row := range x {
			m, ok := row.(map[string]any)
			if !ok {
				if _, err := fmt.Fprintln(w, cell(row)); err != nil {
					return err
				}
				continue
			}
			values := make([]string, len(headers))
			for i, k := range headers {
				values[i] = cell(m[k])
			}
			if _, err := fmt.Fprintln(w, strings.Join(values, "\t")); err != nil {
				return err
			}
		}
	default:
		_, err := fmt.Fprintln(w, cell(v))
		return err
	}
	return nil
}
