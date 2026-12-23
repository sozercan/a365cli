package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/sozercan/a365cli/internal/commands"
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

// listTools fetches a server's live tool list. JSON-RPC errors returned in an
// HTTP 200 envelope are errors, not an empty list.
func listTools(ctx *commands.Context, service config.Service) ([]mcp.ToolInfo, error) {
	client, err := ctx.Connect(service)
	if err != nil {
		return nil, err
	}
	resp, err := client.ListTools(ctx.Ctx)
	if err != nil {
		return nil, fmt.Errorf("list tools: %w", err)
	}
	if resp.Error != nil {
		return nil, fmt.Errorf("list tools: %w", resp.Error)
	}
	if resp.Result == nil {
		return nil, errors.New("list tools: empty result")
	}
	return resp.Result.Tools, nil
}

type serviceTools struct {
	tools []mcp.ToolInfo
	err   error
}

// noTools describes a server that answered with an empty tool list. The
// gateway does so both for a server that does not exist and for one that the
// account may not use, without saying which.
const noTools = "lists no tools (not found, or not available to this account)"

// listServiceTools fetches each service's tools, retaining input order and
// per-service failures. A missing gateway sign-in fails them all alike, so it
// is reported once, but only if a service needs it.
func listServiceTools(ctx *commands.Context, services []config.Service) ([]serviceTools, error) {
	for _, service := range services {
		if service.SignIn == config.GatewaySignIn {
			if err := ctx.EnsureAuth(); err != nil {
				return nil, err
			}
			break
		}
	}

	// Cover the 25 configured services in two waves without unbounded
	// fan-out for larger custom catalogs.
	const maxConcurrent = 13
	slots := make(chan struct{}, maxConcurrent)
	results := make([]serviceTools, len(services))
	var wg sync.WaitGroup
	for i, service := range services {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			results[i].tools, results[i].err = listTools(ctx, service)
		})
	}
	wg.Wait()
	return results, nil
}

// configuredServices returns every configured service, by name.
func configuredServices() []config.Service {
	return slices.SortedFunc(slices.Values(config.Services), func(a, b config.Service) int {
		return strings.Compare(a.Name, b.Name)
	})
}

// APIServersCmd lists all known MCP servers and probes for tool counts.
type APIServersCmd struct {
	Probe bool `help:"Connect to each server and count tools" default:"false"`
}

func (c *APIServersCmd) Run(ctx *commands.Context) error {
	services := configuredServices()
	rows := make([]map[string]any, len(services))
	for i, service := range services {
		rows[i] = map[string]any{"service": service.Name, "server": service.Server}
	}
	if !c.Probe {
		return ctx.Output.PrintList("servers", output.APIServerColumns, rows)
	}

	results, err := listServiceTools(ctx, services)
	if err != nil {
		return err
	}
	for i, result := range results {
		status := "ok"
		switch {
		case result.err != nil:
			status = "error: " + result.err.Error()
		case len(result.tools) == 0:
			status = noTools
		}
		rows[i]["tools"] = len(result.tools)
		rows[i]["status"] = status
	}
	return ctx.Output.PrintList("servers", output.APIServerProbeColumns, rows)
}

// APIToolsCmd lists tools for a service, or prints one tool's full definition.
type APIToolsCmd struct {
	Service string `arg:"" help:"Service name (e.g. teams) or gateway server name (e.g. mcp_JiraServer)"`
	Tool    string `arg:"" optional:"" help:"Tool name; prints its full input schema"`
}

func (c *APIToolsCmd) Run(ctx *commands.Context) error {
	service, err := lookupService(c.Service)
	if err != nil {
		return err
	}

	tools, err := listTools(ctx, service)
	if err != nil {
		return err
	}

	if c.Tool != "" {
		for _, tool := range tools {
			if tool.Name == c.Tool {
				return ctx.Output.PrintItem(map[string]any{
					"name":        tool.Name,
					"description": tool.Description,
					"inputSchema": tool.InputSchema,
				})
			}
		}
		return fmt.Errorf("tool %q not found on %s", c.Tool, c.Service)
	}

	if len(tools) == 0 && ctx.Output.Format == output.FormatHuman {
		fmt.Fprintf(ctx.Output.Writer, "%s %s\n", c.Service, noTools)
		return nil
	}

	rows := make([]map[string]any, 0, len(tools))
	for _, tool := range tools {
		row := map[string]any{
			"name":        tool.Name,
			"description": tool.Description,
			"required":    "[]",
		}
		if schema, ok := tool.InputSchema.(map[string]any); ok {
			if req, exists := schema["required"]; exists && req != nil {
				reqJSON, _ := json.Marshal(req)
				row["required"] = string(reqJSON)
			}
		}
		rows = append(rows, row)
	}

	return ctx.Output.PrintList("tools", output.APIToolColumns, rows)
}

// APICallCmd calls an MCP tool directly with raw JSON arguments.
type APICallCmd struct {
	Service string `arg:"" help:"Service name (e.g. teams) or gateway server name (e.g. mcp_JiraServer)"`
	Tool    string `arg:"" help:"MCP tool name (e.g. ListTeams, GetMessage)"`
	Args    string `arg:"" help:"JSON arguments" optional:"" default:"{}"`
}

func (c *APICallCmd) Run(ctx *commands.Context) error {
	service, err := lookupService(c.Service)
	if err != nil {
		return err
	}

	var args map[string]any
	if err := json.Unmarshal([]byte(c.Args), &args); err != nil {
		return fmt.Errorf("invalid JSON arguments: %w", err)
	}

	// A raw call is confirmed exactly when the command for the tool would be.
	// The effect of a tool a365 has no command for is unknown, so that is
	// confirmed as well.
	summary := fmt.Sprintf("call %s on %s", c.Tool, c.Service)
	if !ctx.DryRun && commands.EffectOf(service, c.Tool, args) == commands.EffectUnknown {
		summary += " (a365 does not know whether it changes anything)"
	}
	data, performed, err := ctx.Perform(commands.Operation{
		Service: service,
		Tool:    c.Tool,
		Args:    args,
		Action:  "api.call",
		Summary: summary,
		Preview: map[string]any{"service": c.Service},
	})
	if err != nil || !performed {
		return err
	}
	return ctx.Output.PrintItem(data)
}
