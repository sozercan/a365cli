package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// APICmd groups API explorer subcommands (dev/debug tool).
type APICmd struct {
	Servers  APIServersCmd  `cmd:"" help:"List all MCP servers and their tool counts"`
	Discover APIDiscoverCmd `cmd:"" help:"Discover available MCP servers from agent365 gateway"`
	Tools    APIToolsCmd    `cmd:"" help:"List tools for a service, or show one tool's full schema"`
	Call     APICallCmd     `cmd:"" help:"Call an MCP tool directly with raw JSON arguments"`
	Coverage APICoverageCmd `cmd:"" help:"Diff live tool schemas against the checked-in snapshot"`
}

// lookupService resolves a service name or a raw gateway server name (mcp_*),
// so servers without commands can be explored too.
func lookupService(name string) (config.Service, error) {
	service, ok := config.LookupService(name)
	if !ok {
		return service, fmt.Errorf("unknown service %q: use a name from 'a365 api servers' or a gateway server name such as mcp_JiraServer", name)
	}
	return service, nil
}

// noTools describes a server that answered with an empty tool list. The
// gateway does so both for a server that does not exist and for one that the
// account may not use, without saying which.
const noTools = "lists no tools (not found, or not available to this account)"

// listTools fetches a server's live tool list.
func (c *Context) listTools(ctx context.Context, service config.Service) ([]mcp.ToolInfo, error) {
	client, err := c.client(service)
	if err != nil {
		return nil, err
	}
	if err := client.Initialize(ctx); err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	tools, err := client.ListTools(ctx)
	if err != nil {
		return nil, fmt.Errorf("list tools: %w", err)
	}
	return tools, nil
}

type serviceTools struct {
	tools []mcp.ToolInfo
	err   error
}

// listServiceTools fetches each service's tools, retaining input order and
// per-service failures. A missing gateway sign-in fails them all alike, so it
// is reported once, but only if a service needs it.
func listServiceTools(ctx *Context, services []config.Service) ([]serviceTools, error) {
	if slices.ContainsFunc(services, func(s config.Service) bool { return s.SignIn == config.GatewaySignIn }) {
		if _, err := ctx.tokens(config.GatewaySignIn); err != nil {
			return nil, err
		}
	}
	probeCtx, flush := mcp.BatchSessions(ctx.Ctx)
	// Cover the 25 configured services in two waves without unbounded
	// fan-out for larger custom catalogs.
	slots := make(chan struct{}, 13)
	results := make([]serviceTools, len(services))
	var wg sync.WaitGroup
	for i, service := range services {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			results[i].tools, results[i].err = ctx.listTools(probeCtx, service)
		})
	}
	wg.Wait()
	flush()
	return results, nil
}

// APIServersCmd lists all known MCP servers and probes for tool counts.
type APIServersCmd struct {
	Probe bool `help:"Connect to each server and count tools" default:"false"`
}

func (c *APIServersCmd) Run(ctx *Context) error {
	rows := make([]object, len(config.Services))
	for i, service := range config.Services {
		rows[i] = object{"service": service.Name, "server": service.Server}
	}
	if !c.Probe {
		return ctx.Output.PrintList(output.Servers, rows)
	}
	results, err := listServiceTools(ctx, config.Services)
	if err != nil {
		return err
	}
	for i, result := range results {
		rows[i]["tools"], rows[i]["status"] = len(result.tools), "ok"
		if result.err != nil {
			rows[i]["status"] = "error: " + result.err.Error()
		} else if len(result.tools) == 0 {
			rows[i]["status"] = noTools
		}
	}
	return ctx.Output.PrintList(output.ProbedServers, rows)
}

// APIToolsCmd lists tools for a service, or prints one tool's full definition.
type APIToolsCmd struct {
	Service string `arg:"" help:"Service name (e.g. teams) or gateway server name (e.g. mcp_JiraServer)"`
	Tool    string `arg:"" optional:"" help:"Tool name; prints its full input schema"`
}

func (c *APIToolsCmd) Run(ctx *Context) error {
	service, err := lookupService(c.Service)
	if err != nil {
		return err
	}
	tools, err := ctx.listTools(ctx.Ctx, service)
	if err != nil {
		return err
	}
	if c.Tool != "" {
		i := slices.IndexFunc(tools, func(t mcp.ToolInfo) bool { return t.Name == c.Tool })
		if i < 0 {
			return fmt.Errorf("tool %q not found on %s", c.Tool, c.Service)
		}
		return ctx.Output.PrintItem(object{"name": tools[i].Name, "description": tools[i].Description, "inputSchema": tools[i].InputSchema})
	}
	if len(tools) == 0 && ctx.Output.Format == output.FormatHuman {
		return ctx.Output.PrintMessage(c.Service+" "+noTools, nil)
	}
	rows := make([]object, len(tools))
	for i, tool := range tools {
		rows[i] = object{"name": tool.Name, "description": tool.Description, "required": "[]"}
		if schema, _ := tool.InputSchema.(object); schema["required"] != nil {
			required, _ := json.Marshal(schema["required"])
			rows[i]["required"] = string(required)
		}
	}
	return ctx.Output.PrintList(output.Tools, rows)
}

// APICallCmd calls an MCP tool directly with raw JSON arguments.
type APICallCmd struct {
	Service string `arg:"" help:"Service name (e.g. teams) or gateway server name (e.g. mcp_JiraServer)"`
	Tool    string `arg:"" help:"MCP tool name (e.g. ListTeams, GetMessage)"`
	Args    string `arg:"" help:"JSON arguments" optional:"" default:"{}"`
}

func (c *APICallCmd) Run(ctx *Context) error {
	service, err := lookupService(c.Service)
	if err != nil {
		return err
	}
	var args object
	if err := json.Unmarshal([]byte(c.Args), &args); err != nil {
		return fmt.Errorf("invalid JSON arguments: %w", err)
	}
	op := Operation{
		Service: service, Tool: c.Tool, Args: args,
		Action:  "api.call",
		Summary: fmt.Sprintf("call %s on %s", c.Tool, c.Service),
		Preview: object{"service": c.Service},
	}
	if ctx.DryRun {
		return ctx.preview(op) // even of a read
	}
	// A raw call is confirmed exactly when the command for the tool would be.
	// The effect of a tool a365 has no command for is unknown, so that is
	// confirmed as well.
	if EffectOf(service, c.Tool, args) == EffectUnknown {
		op.Summary += " (a365 does not know whether it changes anything)"
	}
	return ctx.Run(op)
}
