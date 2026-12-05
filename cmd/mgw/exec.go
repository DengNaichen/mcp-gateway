package main

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/DengNaichen/mcp-gateway/internal/apiclient"
	"github.com/DengNaichen/mcp-gateway/internal/apitypes"
	"github.com/DengNaichen/mcp-gateway/internal/workspace"
)

const approvalExitCode = 75

var errApprovalRequired = errors.New("approval required")

func (c *command) runExec(args []string, opts gatewayCommandOptions) error {
	fs := flag.NewFlagSet(commandName()+" exec", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	service := fs.String("service", "gh", "Controlled GitHub CLI source ID")
	skill := fs.String("skill", "", "Declare a skill ID")
	approval := fs.String("approval", "", "Retry with this approval ID")
	defaultScope := opts.ScopeMode
	if defaultScope == "" {
		defaultScope = "auto"
	}
	defaultAgent := opts.Agent
	if defaultAgent == "" {
		defaultAgent = "gatewayctl"
	}
	scopeMode := fs.String("scope", defaultScope, "Sign a scope automatically or turn signing off")
	agent := fs.String("agent", defaultAgent, "Agent identity for scope signing")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() == 0 {
		return fmt.Errorf("usage: %s [-service gh] [-skill id] [-approval id] [-scope auto|off] [-agent gatewayctl] [--] <gh arguments>", fs.Name())
	}
	if !workspace.IsKnownAgent(*agent) {
		return fmt.Errorf("unknown scope agent %q", *agent)
	}
	var signScope func([]byte) (string, error)
	switch *scopeMode {
	case "auto":
		key, err := workspace.LoadScopeKey("")
		if err != nil {
			return fmt.Errorf("scope auto could not read scope.key: %w (use -scope off for an explicitly unsigned request)", err)
		}
		cwd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("determine scope working directory: %w", err)
		}
		signScope = func(body []byte) (string, error) {
			hash, _, _, err := workspace.CanonicalArgsHashJSON(body, workspace.CurrentContextField())
			if err != nil {
				return "", err
			}
			return workspace.SignToken(key, workspace.Claims{Agent: *agent, Cwd: cwd, Op: "cli_exec", ArgsHash: hash})
		}
	case "off":
	default:
		return errors.New("exec -scope must be auto or off")
	}

	in := apitypes.CLIExecRequest{ServiceID: *service, SkillID: *skill, ApprovalID: *approval, Argv: fs.Args()}
	out, err := c.client.CLIExec(c.ctx, in, signScope)
	if err != nil {
		return err
	}
	if _, pending := apiclient.PendingApproval(out); !pending {
		return c.agentOutput(out)
	}

	// The scope and command arguments stay with the caller. The challenge
	// prints a retry instruction without echoing a potentially private body.
	retry := fmt.Sprintf("Rerun the same command with -approval=%s immediately after exec, replacing any existing -approval.", out.Approval.ApprovalID)
	err = writePrettyValueJSON(c.out, struct {
		apitypes.InvokeResult
		ApprovalID   string `json:"approval_id"`
		RetryCommand string `json:"retry_command"`
	}{InvokeResult: out, ApprovalID: out.Approval.ApprovalID, RetryCommand: retry})
	if err != nil {
		return err
	}
	return errApprovalRequired
}
