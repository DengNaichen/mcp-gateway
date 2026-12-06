package apiclient

import (
	"testing"

	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
)

func TestUpstreamTargetChanged(t *testing.T) {
	httpSource := apitypes.Server{Kind: "http", Endpoint: "https://api.example.com"}
	stdio := apitypes.Server{Kind: "mcp", Transport: "stdio", Command: "/bin/sh", Args: []string{"a"}, WorkDir: "/tmp"}
	cli := apitypes.Server{Kind: "cli", Command: "/usr/bin/gh", CommandSHA256: "ab"}
	with := func(s apitypes.Server, edit func(*apitypes.Server)) apitypes.Server {
		s.Args = append([]string(nil), s.Args...)
		edit(&s)
		return s
	}
	for name, tc := range map[string]struct {
		current, next apitypes.Server
		want          bool
	}{
		"http metadata":            {httpSource, with(httpSource, func(s *apitypes.Server) { s.Name, s.Command = "x", "/bin/sh" }), false},
		"http endpoint":            {httpSource, with(httpSource, func(s *apitypes.Server) { s.Endpoint = "https://x.example.com" }), true},
		"http empty to explicit":   {httpSource, with(httpSource, func(s *apitypes.Server) { s.Transport = "http" }), true},
		"stdio env":                {stdio, with(stdio, func(s *apitypes.Server) { s.Env = map[string]string{"A": "${A}"} }), false},
		"stdio endpoint is unused": {stdio, with(stdio, func(s *apitypes.Server) { s.Endpoint = "https://x.example.com" }), false},
		"stdio command":            {stdio, with(stdio, func(s *apitypes.Server) { s.Command = "/bin/cat" }), true},
		"stdio args":               {stdio, with(stdio, func(s *apitypes.Server) { s.Args = []string{"b"} }), true},
		"stdio work_dir":           {stdio, with(stdio, func(s *apitypes.Server) { s.WorkDir = "/" }), true},
		"stdio to remote":          {stdio, with(stdio, func(s *apitypes.Server) { s.Transport = "http" }), true},
		"cli pin omitted":          {cli, with(cli, func(s *apitypes.Server) { s.CommandSHA256 = "" }), false},
		"cli pin":                  {cli, with(cli, func(s *apitypes.Server) { s.CommandSHA256 = "cd" }), true},
		"kind":                     {httpSource, with(httpSource, func(s *apitypes.Server) { s.Kind = "mcp" }), true},
	} {
		if got := UpstreamTargetChanged(tc.current, tc.next); got != tc.want {
			t.Errorf("%s: got %v, want %v", name, got, tc.want)
		}
	}
}
