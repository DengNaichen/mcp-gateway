package main

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"gatewaylab/cmd/gatewayctl/internal/redact"

	"path/filepath"
	"strings"

	"gatewaylab/internal/apiclient"
	"gatewaylab/internal/apitypes"
	"gatewaylab/internal/buildinfo"
	"gatewaylab/internal/clientconfig"
	"gatewaylab/internal/clientplugin"
	"gatewaylab/internal/workspace"
)

func run() error {
	return runWithArgs(os.Args[1:], os.Stdout)
}

func runWithArgs(rawArgs []string, stdout io.Writer) error {
	return execute(context.Background(), rawArgs, os.Stdin, stdout, os.Stderr)
}

func execute(ctx context.Context, rawArgs []string, stdin io.Reader, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("gatewayctl", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	endpoint := fs.String("url", "", "Gateway URL (default GATEWAY_URL or the channel loopback address)")
	actor := fs.String("actor", "developer", "Simulated policy identity")
	args := fs.String("args", "{}", "Tool arguments as JSON")
	fields := fs.String("fields", "", "Comma-separated response projection paths")
	contextText := fs.String("context", "", "Context for discovery")
	summary := fs.Bool("summary", false, "Return capability summaries without schemas")
	includeDemo := fs.Bool("demo", false, "Include built-in demo tools in discovery")
	scopeMode := fs.String("scope", "auto", "Sign a scope automatically (auto) or turn signing off (off)")
	agent := fs.String("agent", "gatewayctl", "Agent identity for scope signing")
	tokenSource := fs.String("token", "", "Bearer token source: environment variable name or - for stdin")
	fs.StringVar(tokenSource, "from-env", "", "Environment variable containing the bearer token")
	var output string
	fs.StringVar(&output, "o", "auto", "Output format: auto, table, json")
	fs.StringVar(&output, "output", "auto", "Output format: auto, table, json")
	if err := fs.Parse(rawArgs); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return printHelp(stdout, fs, "")
		}
		return errors.New("invalid global flag (see gatewayctl --help)")
	}
	if fs.NArg() == 0 {
		return errors.New("usage: gatewayctl [flags] <command> (see --help)")
	}
	argsLeft := fs.Args()
	group := argsLeft[0]
	if len(argsLeft) == 2 && (argsLeft[1] == "--help" || argsLeft[1] == "-h") {
		return printHelp(stdout, nil, group)
	}
	if output != "auto" && output != "table" && output != "json" {
		return errors.New("-o must be auto, table or json")
	}
	*endpoint = cmp.Or(*endpoint, os.Getenv("GATEWAY_URL"), "http://"+buildinfo.DefaultAddr())
	if err := redact.CheckURL(*endpoint); err != nil {
		return err
	}
	if group == "plugin" {
		return runPluginCommand(argsLeft[1:], *endpoint, stdout)
	}
	c := &command{ttyOutput: output == "auto" && terminal(stdout), ctx: ctx, input: bufio.NewReader(stdin), stdin: stdin, out: stdout, errOut: stderr, endpoint: *endpoint, format: output}
	if group == "tui" {
		return c.tui(argsLeft[1:], *tokenSource)
	}
	token, err := c.token(group, *tokenSource)
	if err != nil {
		return err
	}
	c.client = apiclient.New(*endpoint, apiclient.WithToken(token))
	var runErr error
	switch group {
	case "exec", "list", "search", "schema", "call":
		runErr = c.agentCommand(argsLeft, gatewayCommandOptions{Actor: *actor, RawJSONArgs: *args, Fields: *fields, ContextText: *contextText, Summary: *summary, IncludeDemo: *includeDemo, ScopeMode: *scopeMode, Agent: *agent})
	default:
		runErr = c.manage(argsLeft)
	}
	if errors.Is(runErr, flag.ErrHelp) {
		return nil
	}
	return privateError(runErr, token)
}

// token resolves the bearer token from an explicit -token source (an
// environment variable name, or - for one line of stdin) or the group's
// default variables.
func (c *command) token(group, source string) (string, error) {
	switch source {
	case "":
		return defaultToken(group), nil
	case "-":
		source = ""
	}
	return c.secret(source, false)
}

func defaultToken(group string) string {
	switch group {
	case "status", "auth", "server", "tool", "model", "scope", "policy", "skill", "approval", "events", "traces", "maintenance", "tui":
	default:
		return os.Getenv("GATEWAY_TOKEN")
	}
	dev := ""
	if buildinfo.Current().Channel == "dev" {
		dev = os.Getenv("GATEWAY_DEV_ADMIN_TOKEN")
	}
	return cmp.Or(os.Getenv("GATEWAY_TOKEN"), dev, os.Getenv("GATEWAY_ADMIN_TOKEN"))
}

type gatewayCommandOptions struct {
	Actor, RawJSONArgs, Fields, ContextText, ScopeMode, Agent string
	Summary, IncludeDemo                                      bool
}

func (c *command) agentCommand(args []string, o gatewayCommandOptions) error {
	var raw json.RawMessage
	options := func(op, id string) []apiclient.CallOption {
		sign := func(body []byte) (string, error) { return signGatewayScope(o.ScopeMode, o.Agent, op, body, id) }
		return []apiclient.CallOption{apiclient.WithScopeSigner(sign), apiclient.WithAgent(o.Agent), apiclient.WithResponseJSON(&raw)}
	}
	var err error
	switch args[0] {
	case "exec":
		return c.runExec(args[1:], o)
	case "list":
		_, err = c.client.CatalogWithOptions(c.ctx, o.Actor, o.IncludeDemo, options("catalog", "")...)
	case "search":
		if len(args) < 2 {
			return errors.New("search requires an intent")
		}
		in := apitypes.DiscoverRequest{Intent: strings.Join(args[1:], " "), Actor: o.Actor, Context: o.ContextText, IncludeDemo: o.IncludeDemo}
		opts := options("discover_tools", "")
		if o.Summary {
			_, err = c.client.DiscoverSummaryWithOptions(c.ctx, in, opts...)
		} else {
			_, err = c.client.DiscoverWithOptions(c.ctx, in, opts...)
		}
	case "schema":
		if len(args) != 2 {
			return errors.New("schema requires one tool id")
		}
		_, err = c.client.ToolSchemaWithOptions(c.ctx, args[1], o.Actor, options("get_tool_schema", args[1])...)
	case "call":
		a := &action{FlagSet: flag.NewFlagSet("call", flag.ContinueOnError), args: args[1:], out: c.out}
		a.SetOutput(io.Discard)
		approval := a.String("approval", "", "Retry with an approved request ID")
		if err := a.parse("<tool_id>"); err != nil {
			return err
		}
		in := apitypes.InvokeRequest{Actor: o.Actor, ToolID: a.Arg(0), ApprovalID: *approval}
		if err := json.Unmarshal([]byte(o.RawJSONArgs), &in.Arguments); err != nil {
			return errors.New("invalid JSON tool arguments")
		}
		if o.Fields != "" {
			in.Fields = strings.Split(o.Fields, ",")
		}
		result, err := c.client.InvokeWithOptions(c.ctx, in, options("invoke_tool", "")...)
		if err != nil {
			return err
		}
		if challenge, pending := apiclient.PendingApproval(result); pending {
			var envelope map[string]json.RawMessage
			if err := json.Unmarshal(raw, &envelope); err != nil {
				return err
			}
			id, err := json.Marshal(challenge.ApprovalID)
			if err != nil {
				return err
			}
			envelope["approval_id"] = id
			if err := writePrettyValueJSON(c.out, envelope); err != nil {
				return err
			}
			return errApprovalRequired
		}

	}
	if err != nil {
		return err
	}
	if c.format == "table" {
		return c.render(raw)
	}
	return writePrettyRawJSON(c.out, raw)
}

func signGatewayScope(mode, agent, op string, rawBody []byte, toolID string) (string, error) {
	if mode == "" {
		mode = "auto"
	}
	if agent == "" {
		agent = "gatewayctl"
	}
	if !workspace.IsKnownAgent(agent) {
		return "", fmt.Errorf("unknown scope agent %q", agent)
	}
	switch mode {
	case "off":
		return "", nil
	case "auto":
	default:
		return "", errors.New("-scope must be auto or off")
	}
	key, err := workspace.LoadScopeKey("")
	if errors.Is(err, workspace.ErrScopeKeyMissing) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read scope.key: %w", err)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("determine scope working directory: %w", err)
	}
	ctxField := workspace.CurrentContextField()
	var hash string
	switch {
	case len(rawBody) > 0:
		hash, _, _, err = workspace.CanonicalArgsHashJSON(rawBody, ctxField)
	case op == "get_tool_schema" && toolID != "":
		hash, err = workspace.CanonicalArgsHash(map[string]any{"tool_id": toolID}, ctxField)
	default:
		hash, err = workspace.CanonicalArgsHash(nil, ctxField)
	}
	if err != nil {
		return "", fmt.Errorf("hash scope payload: %w", err)
	}
	return workspace.SignToken(key, workspace.Claims{Agent: agent, Cwd: cwd, Op: op, ArgsHash: hash})
}

func runPluginCommand(args []string, defaultURL string, stdout io.Writer) error {
	if len(args) < 1 {
		return fmt.Errorf("usage: gatewayctl plugin <status|check|install|update|remove|verify-prompt> [flags]")
	}
	action := args[0]
	fs := flag.NewFlagSet("gatewayctl plugin "+action, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	clientList := strings.Join(clientconfig.ClientIDs(), "|")
	clientFlag := fs.String("client", "", "Target client ("+clientList+"|all)")
	urlFlag := fs.String("url", defaultURL, "Gateway base or MCP endpoint URL")
	homeFlag := fs.String("home", "", "Override user home directory")
	stateFlag := fs.String("state", "", "Override plugin state directory")
	dataFlag := fs.String("data", "", "Gateway data directory")
	binFlag := fs.String("bin", "", "Override hook binary path")
	if err := fs.Parse(args[1:]); err != nil {
		return err
	}

	target := strings.TrimSpace(*clientFlag)
	if target == "" && fs.NArg() == 1 {
		target = strings.TrimSpace(fs.Arg(0))
	} else if fs.NArg() > 0 && !(target != "" && fs.NArg() == 0) {
		return fmt.Errorf("unexpected arguments: %v", fs.Args())
	}
	if target == "" && (action == "status" || action == "check" || action == "verify-prompt") {
		target = "all"
	}
	if target == "" {
		return fmt.Errorf("plugin %s requires -client <%s|all>", action, clientList)
	}

	targets, isAll, err := resolvePluginTargets(target)
	if err != nil {
		return err
	}

	home, configEnv, err := resolvePluginHome(*homeFlag)
	if err != nil {
		return err
	}
	dataDir := strings.TrimSpace(*dataFlag)
	if dataDir != "" {
		if abs, absErr := filepath.Abs(dataDir); absErr == nil {
			dataDir = abs
		}
	} else if strings.TrimSpace(*homeFlag) == "" && strings.TrimSpace(os.Getenv("GATEWAY_CLIENT_CONFIG_HOME")) == "" {
		dataDir = clientconfig.ResolveClientDataDir("", configEnv)
	}
	slug := buildinfo.Current().Slug
	stateDir := strings.TrimSpace(*stateFlag)
	if stateDir == "" {
		stateDir = filepath.Join(home, "."+slug, "plugins")
	}
	mgr := clientplugin.New(clientplugin.Options{
		HomeDir:       home,
		StateDir:      stateDir,
		DataDir:       dataDir,
		BinPath:       strings.TrimSpace(*binFlag),
		Getenv:        configEnv,
		ClientConfigs: clientconfig.New(home, filepath.Join(home, "."+slug, "client-config"), configEnv),
	})
	mcpURL := resolveMCPEndpoint(*urlFlag)

	switch action {
	case "status":
		return printPluginStatuses(stdout, mgr.Statuses(mcpURL), targets, isAll)
	case "check":
		if _, err := mgr.CheckUpdates(context.Background()); err != nil {
			return err
		}
		return printPluginStatuses(stdout, mgr.Statuses(mcpURL), targets, isAll)
	case "verify-prompt":
		return printVerifyPrompts(stdout, mgr, mcpURL, targets, isAll)
	case "install":
		return applyPluginAction(stdout, pluginActionOptions{Mgr: mgr, MCPURL: mcpURL, Targets: targets, AllTargets: isAll})
	case "update":
		return updatePluginTargets(stdout, mgr, mcpURL, targets, isAll)
	case "remove":
		return removePluginTargets(stdout, mgr, mcpURL, targets, isAll)
	default:
		return fmt.Errorf("unknown plugin action %q", action)
	}
}

func resolvePluginTargets(target string) ([]string, bool, error) {
	norm := strings.ToLower(strings.TrimSpace(target))
	ids := clientconfig.ClientIDs()
	if norm == "all" {
		return ids, true, nil
	}
	if spec, ok := clientconfig.LookupClient(norm); ok {
		return []string{spec.ID}, false, nil
	}
	return nil, false, fmt.Errorf("unknown client %q (expected %s, or all)", target, strings.Join(ids, ", "))
}

func resolvePluginHome(override string) (string, func(string) string, error) {
	if h := strings.TrimSpace(override); h != "" {
		return h, func(string) string { return "" }, nil
	}
	if h := strings.TrimSpace(os.Getenv("GATEWAY_CLIENT_CONFIG_HOME")); h != "" {
		return h, func(string) string { return "" }, nil
	}
	h, err := os.UserHomeDir()
	if err != nil {
		return "", nil, fmt.Errorf("resolve home directory: %w", err)
	}
	return h, os.Getenv, nil
}

func resolveMCPEndpoint(raw string) string {
	return clientconfig.ClientEndpoint(raw, "")
}

type pluginActionOptions struct {
	Mgr        *clientplugin.Manager
	MCPURL     string
	Targets    []string
	AllTargets bool
	Update     bool
}

func applyPluginAction(stdout io.Writer, opts pluginActionOptions) error {
	var errs []error
	for _, id := range opts.Targets {
		var err error
		if opts.Update {
			err = opts.Mgr.Update(id, opts.MCPURL)
		} else {
			err = opts.Mgr.Install(id, opts.MCPURL)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return printPluginStatuses(stdout, opts.Mgr.Statuses(opts.MCPURL), opts.Targets, opts.AllTargets)
}

func updatePluginTargets(stdout io.Writer, mgr *clientplugin.Manager, mcpURL string, targets []string, isAll bool) error {
	if !isAll {
		return applyPluginAction(stdout, pluginActionOptions{Mgr: mgr, MCPURL: mcpURL, Targets: targets, Update: true})
	}
	installed := installedMap(mgr.Statuses(mcpURL))
	var selected []string
	for _, id := range targets {
		st, ok := installed[id]
		if ok && (st.CanUpdate || st.CanRemove) {
			selected = append(selected, id)
		}
	}
	if len(selected) == 0 {
		return printPluginStatuses(stdout, mgr.Statuses(mcpURL), targets, true)
	}
	return applyPluginAction(stdout, pluginActionOptions{Mgr: mgr, MCPURL: mcpURL, Targets: selected, AllTargets: true, Update: true})
}

func removePluginTargets(stdout io.Writer, mgr *clientplugin.Manager, mcpURL string, targets []string, isAll bool) error {
	installed := installedMap(mgr.Statuses(mcpURL))
	var errs []error
	for _, id := range targets {
		if isAll {
			st, ok := installed[id]
			if !ok || !st.CanRemove {
				continue
			}
		}
		if err := mgr.Remove(id); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", id, err))
		}
	}
	if len(errs) > 0 {
		return errors.Join(errs...)
	}
	return printPluginStatuses(stdout, mgr.Statuses(mcpURL), targets, isAll)
}

func installedMap(statuses []clientplugin.Status) map[string]clientplugin.Status {
	out := make(map[string]clientplugin.Status, len(statuses))
	for _, st := range statuses {
		out[st.ID] = st
	}
	return out
}

func printPluginStatuses(stdout io.Writer, statuses []clientplugin.Status, targets []string, isAll bool) error {
	if isAll {
		return writePrettyValueJSON(stdout, statuses)
	}
	for _, st := range statuses {
		if st.ID == targets[0] {
			return writePrettyValueJSON(stdout, st)
		}
	}
	return fmt.Errorf("client %q not found in status output", targets[0])
}

func printVerifyPrompts(stdout io.Writer, mgr *clientplugin.Manager, mcpURL string, targets []string, isAll bool) error {
	type promptEntry struct {
		Client   string `json:"client"`
		Endpoint string `json:"endpoint"`
		Prompt   string `json:"prompt"`
	}
	if !isAll {
		id := targets[0]
		return writePrettyValueJSON(stdout, promptEntry{
			Client:   id,
			Endpoint: clientconfig.ClientEndpoint(mcpURL, id),
			Prompt:   mgr.VerificationPrompt(id, mcpURL),
		})
	}
	entries := make([]promptEntry, 0, len(targets))
	for _, id := range targets {
		entries = append(entries, promptEntry{
			Client:   id,
			Endpoint: clientconfig.ClientEndpoint(mcpURL, id),
			Prompt:   mgr.VerificationPrompt(id, mcpURL),
		})
	}
	return writePrettyValueJSON(stdout, entries)
}

func writePrettyValueJSON(stdout io.Writer, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encode output: %w", err)
	}
	return writePrettyRawJSON(stdout, raw)
}

func writePrettyRawJSON(stdout io.Writer, raw []byte) error {
	var pretty bytes.Buffer
	if err := json.Indent(&pretty, raw, "", "  "); err != nil {
		return fmt.Errorf("format response: %w", err)
	}
	if _, err := fmt.Fprintln(stdout, pretty.String()); err != nil {
		return fmt.Errorf("write output: %w", err)
	}
	return nil
}

func main() {
	if err := run(); err != nil {
		if errors.Is(err, errApprovalRequired) {
			os.Exit(approvalExitCode)
		}
		if _, writeErr := fmt.Fprintln(os.Stderr, err); writeErr != nil {
			os.Exit(2)
		}
		os.Exit(1)
	}
}
