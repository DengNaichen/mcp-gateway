package redact

import (
	"slices"
	"testing"
)

func TestURLAndArgs(t *testing.T) {
	for raw, want := range map[string]string{
		"https://mcp.example/mcp":             "https://mcp.example/mcp",
		"https://mcp.example/mcp?region=us":   "https://mcp.example/mcp?region=us",
		"https://u:p@mcp.example/mcp":         Placeholder,
		"https://mcp.example/mcp?api_key=abc": Placeholder,
		"://bad":                              Placeholder,
	} {
		if got := URL(raw); got != want {
			t.Errorf("URL(%q) = %q, want %q", raw, got, want)
		}
	}
	if got := Args([]string{"serve", "--token=abc"}); !slices.Equal(got, []string{Placeholder}) {
		t.Errorf("credential option shown: %q", got)
	}
	if got := Args([]string{"--url", "https://u:p@db.example", "-v"}); !slices.Equal(got, []string{"--url", Placeholder, "-v"}) {
		t.Errorf("URL argument shown: %q", got)
	}
}

func TestLeaksDecodesEscapes(t *testing.T) {
	for _, text := range []string{
		"bad code abc",
		"bad code a%62c",
		`{"error":"bad abc"}`,
		"bad code ABC",
	} {
		if !Leaks(text, "abc") {
			t.Errorf("Leaks(%q) missed the secret", text)
		}
	}
	if Leaks("nothing here", "abc", "") {
		t.Error("false positive")
	}
}

func TestCallbackSecrets(t *testing.T) {
	got := CallbackSecrets("http://127.0.0.1:1/callback?code=C0DE&state=S7#x=F")
	for _, want := range []string{"C0DE", "S7", "F"} {
		if !slices.Contains(got, want) {
			t.Errorf("%q missing from %q", want, got)
		}
	}
}
