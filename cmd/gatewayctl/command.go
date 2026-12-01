package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"text/tabwriter"

	"gatewaylab/internal/apiclient"
)

type command struct {
	ctx              context.Context
	client           *apiclient.Client
	endpoint, format string
	stdin            io.Reader
	input            *bufio.Reader
	out, errOut      io.Writer
}

var commands = map[string]string{
	"events": "list | show | follow", "traces": "list | show", "maintenance": "status | run | show | artifact | cancel | publish | rollback",
	"scope": "show | enforce | repo add/rm | grant | revoke | rule rm | snippet", "policy": "list | add | rm | eval", "skill": "list | save | rm", "approval": "list | show | approve | deny",
	"status": "Runtime health, authorization, readiness and approvals", "auth": "status",
	"server": "list | show | add | save | import-openapi | enable | disable | patch | sync | rm | cred list/set/unset | oauth login/clear",
	"tool":   "list | enable | disable | set | rm", "model": "status | list | ping | add | set | use | rm",
	"list": "list", "search": "search <intent>", "schema": "schema <tool_id>", "call": "call <tool_id>", "exec": "exec [flags] [--] <gh arguments>",
	"plugin": "status | check | install | update | remove | verify-prompt",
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
		file, ok := c.stdin.(*os.File)
		if ok && terminal(file) {
			// Use the terminal's own line discipline. Restore echo even if the
			// process receives SIGINT or SIGTERM while waiting for a password.
			stty := func(args ...string) error { cmd := exec.Command("stty", args...); cmd.Stdin = file; return cmd.Run() } // #nosec G204 -- fixed terminal modes
			if err := stty("-echo"); err != nil {
				return "", errors.New("cannot mask terminal input")
			}
			defer func() { _ = stty("echo"); _, _ = fmt.Fprintln(c.errOut) }()
			if _, err := fmt.Fprint(c.errOut, "Secret: "); err != nil {
				return "", err
			}
			line := exec.CommandContext(c.ctx, "head", "-n", "1")
			line.Stdin = file
			raw, err := line.Output()
			if err != nil {
				return "", errors.New("secret input interrupted")
			}
			s = string(raw)
		} else {
			raw, err := c.input.ReadString('\n')
			if err != nil && !errors.Is(err, io.EOF) {
				return "", errors.New("cannot read secret input")
			}
			s = raw
		}
	}
	if s = strings.TrimSpace(s); s == "" {
		return "", errors.New("empty secret input")
	}
	return s, nil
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
	return c.format == "table" || c.format == "auto" && terminal(c.out)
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
	dec := json.NewDecoder(strings.NewReader(string(b)))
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
		return strings.Join(strings.Fields(x), " ")
	default:
		b, _ := json.Marshal(v)
		return string(b)
	}
}
func tableValue(w io.Writer, v any) error {
	switch x := v.(type) {
	case map[string]any:
		for _, k := range keys(x) {
			if _, err := fmt.Fprintf(w, "%s\t%s\n", k, cell(x[k])); err != nil {
				return err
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
