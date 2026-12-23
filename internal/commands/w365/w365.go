// Package w365 manages Windows 365 for Agents computer-use sessions.
package w365

import (
	"fmt"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

var w365Service = config.MustService("w365")

// W365Cmd groups Windows 365 for Agents session subcommands.
type W365Cmd struct {
	Start W365StartCmd `cmd:"" help:"Start a Cloud PC session"`
	Get   W365GetCmd   `cmd:"" help:"Get session details"`
	End   W365EndCmd   `cmd:"" help:"End a session and release its Cloud PC"`
}

// W365StartCmd starts a session.
type W365StartCmd struct {
	Kind    string            `help:"Session kind: local, human, or agentic (default: the environment's default)" enum:"local,human,agentic," default:""`
	Width   int               `help:"Display width in pixels" optional:""`
	Height  int               `help:"Display height in pixels" optional:""`
	Browser string            `help:"Browser mode: chromium or legacy" enum:"chromium,legacy," default:""`
	Pool    commands.NonEmpty `help:"Assigned pool ID (requires --kind)" optional:""`
}

func (c *W365StartCmd) Run(ctx *commands.Context) error {
	if c.Pool != "" && c.Kind == "" {
		return fmt.Errorf("--pool requires --kind")
	}
	if c.Width < 0 || c.Height < 0 {
		return fmt.Errorf("--width and --height must be positive")
	}
	props := map[string]any{}
	if c.Width > 0 {
		props["displayWidth"] = c.Width
	}
	if c.Height > 0 {
		props["displayHeight"] = c.Height
	}
	if c.Browser != "" {
		props["browserMode"] = c.Browser
	}
	if c.Pool != "" {
		props["poolId"] = string(c.Pool)
	}
	args := map[string]any{}
	if c.Kind != "" {
		args["sessionKind"] = c.Kind
	}
	if len(props) > 0 {
		args["sessionProperties"] = props
	}

	return ctx.Execute(commands.Operation{
		Service: w365Service,
		Tool:    "mcp_W365ComputerUse_StartSession",
		Args:    args,
		Action:  "w365.start",
		Summary: "start a W365 session",
		Preview: map[string]any{
			"kind":       c.Kind,
			"properties": props,
		},
		Done:       "Session started",
		ShowResult: true,
	})
}

// W365GetCmd gets session details.
type W365GetCmd struct {
	SessionID string `arg:"" help:"Session ID from start"`
}

func (c *W365GetCmd) Run(ctx *commands.Context) error {
	data, err := ctx.Read(w365Service, "mcp_W365ComputerUse_GetSessionDetails", "get session", map[string]any{
		"sessionId": c.SessionID,
	})
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// W365EndCmd ends a session.
type W365EndCmd struct {
	SessionID string `arg:"" help:"Session ID from start"`
}

func (c *W365EndCmd) Run(ctx *commands.Context) error {
	args := map[string]any{"sessionId": c.SessionID}

	return ctx.Execute(commands.Operation{
		Service: w365Service,
		Tool:    "mcp_W365ComputerUse_EndSession",
		Args:    args,
		Action:  "w365.end",
		Summary: fmt.Sprintf("end W365 session %s", c.SessionID),
		Preview: map[string]any{"sessionId": c.SessionID},
		Done:    "Session ended",
	})
}
