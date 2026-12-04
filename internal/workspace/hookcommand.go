package workspace

import (
	"encoding/base64"
	"encoding/binary"
	"regexp"
	"strings"
	"unicode/utf16"
)

var windowsQuoteEscapes = regexp.MustCompile(`([\\]*)("|$)`)

func quoteWindowsHookArg(arg string) string {
	return `"` + windowsQuoteEscapes.ReplaceAllStringFunc(arg, func(s string) string {
		backslashes := strings.TrimSuffix(s, `"`)
		if backslashes != s {
			return backslashes + `\` + s
		}
		return s + s
	}) + `"`
}

func psLiteral(value string) string {
	return "([Text.Encoding]::UTF8.GetString([Convert]::FromBase64String('" +
		base64.StdEncoding.EncodeToString([]byte(value)) + "')))"
}

// WindowsHookCommand launches the native Hook from a command field accepted by
// both PowerShell and cmd.exe hosts. The JSON stream is passed through as bytes.
func WindowsHookCommand(bin, host string, args ...string) string {
	quoted := make([]string, len(args)+1)
	quoted[0] = quoteWindowsHookArg(host)
	for i, arg := range args {
		quoted[i+1] = quoteWindowsHookArg(arg)
	}
	noop := ""
	switch host {
	case "cursor":
		noop = "{}"
	case "antigravity":
		noop = `{"decision":"allow"}`
		for i, arg := range args {
			if arg == "--event" && i+1 < len(args) && (args[i+1] == "SessionStart" || args[i+1] == "PreInvocation") {
				noop = "{}"
			}
		}
	}
	onFailure := "exit 0"
	if noop != "" {
		onFailure = "[Console]::WriteLine(" + psLiteral(noop) + ");exit 0"
	}
	script := `$ErrorActionPreference='Stop'
$ProgressPreference='SilentlyContinue'
$si=[Diagnostics.ProcessStartInfo]::new()
$si.FileName=` + psLiteral(bin) + "\n" + `if([IO.File]::Exists($env:GATEWAY_HOOK_BIN)){$si.FileName=$env:GATEWAY_HOOK_BIN}
$si.Arguments=` + psLiteral(strings.Join(quoted, " ")) + "\n" + `$si.UseShellExecute=$false
$si.CreateNoWindow=$true
$si.RedirectStandardInput=$true
try{$p=[Diagnostics.Process]::Start($si)}catch{` + onFailure + "}\n" + `try{[Console]::OpenStandardInput().CopyTo($p.StandardInput.BaseStream)}
catch [IO.IOException]{}
finally{$p.StandardInput.Close()}
$p.WaitForExit()
exit $p.ExitCode`
	code := make([]byte, 0, len(script)*2)
	for _, unit := range utf16.Encode([]rune(script)) {
		code = binary.LittleEndian.AppendUint16(code, unit)
	}
	return "powershell.exe -NoLogo -NoProfile -NonInteractive -OutputFormat Text -EncodedCommand " + base64.StdEncoding.EncodeToString(code)
}
