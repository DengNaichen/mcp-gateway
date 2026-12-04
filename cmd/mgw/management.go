package main

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
)

type action struct {
	*flag.FlagSet
	args []string
	out  io.Writer
}

// Operands precede flags (e.g. server patch ID --enabled false). Also accept
// the ordinary Go flag ordering and both spellings of explicit booleans.
func (a *action) parse(operands string) error {
	var flags, pos []string
	for i := 0; i < len(a.args); i++ {
		arg := a.args[i]
		if arg == "--" {
			pos = append(pos, a.args[i+1:]...)
			break
		}
		if arg == "-h" || arg == "--help" {
			if _, err := fmt.Fprintf(a.out, "Usage: %s %s %s [flags]\n", commandName(), a.Name(), operands); err != nil {
				return err
			}
			a.SetOutput(a.out)
			a.PrintDefaults()
			return flag.ErrHelp
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			pos = append(pos, arg)
			continue
		}
		name, _, assigned := strings.Cut(strings.TrimLeft(arg, "-"), "=")
		f := a.Lookup(name)
		if f == nil {
			return fmt.Errorf("unknown flag for %s (see --help)", a.Name())
		}
		if _, isBool := f.Value.(interface{ IsBoolFlag() bool }); isBool {
			if !assigned && i+1 < len(a.args) && (a.args[i+1] == "true" || a.args[i+1] == "false") {
				i++
				arg += "=" + a.args[i]
			}
		} else if !assigned {
			if i+1 >= len(a.args) {
				return fmt.Errorf("--%s requires a value", name)
			}
			flags = append(flags, arg)
			i++
			arg = a.args[i]
		}
		flags = append(flags, arg)
	}
	if err := a.Parse(append(append(flags, "--"), pos...)); err != nil {
		return fmt.Errorf("invalid flag value for %s (see --help)", a.Name())
	}
	if a.NArg() != len(strings.Fields(operands)) {
		return fmt.Errorf("usage: %s %s %s [flags]", commandName(), a.Name(), operands)
	}
	return nil
}

func (a *action) provided(name string) bool {
	found := false
	a.Visit(func(f *flag.Flag) {
		if f.Name == name {
			found = true
		}
	})
	return found
}
func csv(s string) []string {
	values := []string{}
	for field := range strings.SplitSeq(s, ",") {
		if v := strings.TrimSpace(field); v != "" {
			values = append(values, v)
		}
	}
	return values
}
func (c *command) readFile(path string) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(c.input)
	}
	if path == "" {
		return nil, errors.New("supply -f <file|->")
	}
	return os.ReadFile(path) // #nosec G304 -- operator-selected local input
}
func (c *command) jsonFile(path string, v any) error {
	raw, err := c.readFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(strings.NewReader(string(raw)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(v); err != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("invalid JSON document or unknown config field")
	}
	return nil
}

type result = map[string]any

func (c *command) manage(args []string) error {
	group := args[0]
	n := 2
	switch group {
	case "status":
		n = 1
	case "server", "scope":
		if len(args) > 1 && (args[1] == "cred" || args[1] == "oauth" || args[1] == "repo" || args[1] == "rule") {
			n = 3
		}
	}
	if len(args) < n {
		return fmt.Errorf("missing action (see %s %s --help)", commandName(), group)
	}
	name := strings.Join(args[:n], " ")
	a := &action{FlagSet: flag.NewFlagSet(name, flag.ContinueOnError), args: args[n:], out: c.out}
	a.SetOutput(io.Discard)
	var value any
	var err error
	switch group {
	case "status", "server", "tool":
		value, err = c.registry(a)
	case "scope":
		value, err = c.scope(a)
	case "policy", "skill", "approval":
		value, err = c.governance(a)
	case "events":
		value, err = c.events(a)
	case "traces":
		value, err = c.traces(a)
	case "maintenance":
		value, err = c.maintenance(a)
	case "model":
		value, err = c.model(a)
	default:
		return errors.New("unknown command (see --help)")
	}
	if errors.Is(err, flag.ErrHelp) {
		return nil
	}
	if err != nil || value == nil {
		return err
	}
	return c.render(value)
}
