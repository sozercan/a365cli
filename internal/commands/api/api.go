package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"sort"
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

// resolveEndpoint maps a configured service alias or a raw gateway server name
// (mcp_*) to its endpoint, so servers not yet in config can be explored.
func resolveEndpoint(service string) (server, endpoint string, err error) {
	server = config.ResolveServer(service)
	if server == "" {
		return "", "", fmt.Errorf("unknown service %q: use a name from 'a365 api servers' or a gateway server name such as mcp_JiraServer", service)
	}
	return server, config.ServerEndpoint(server), nil
}

// listTools fetches a server's live tool list. JSON-RPC errors returned in an
// HTTP 200 envelope are errors, not an empty list.
func listTools(ctx *commands.Context, endpoint string) ([]mcp.ToolInfo, error) {
	client := ctx.NewMCPClient(endpoint)
	if err := client.Initialize(ctx.Ctx); err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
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

// listServiceTools fetches each endpoint once, retaining input order and
// per-service failures. Resolve all names before starting any requests.
func listServiceTools(ctx *commands.Context, services []string) ([]*serviceTools, error) {
	results := make([]*serviceTools, len(services))
	byEndpoint := make(map[string]*serviceTools)
	for i, service := range services {
		_, endpoint, err := resolveEndpoint(service)
		if err != nil {
			return nil, err
		}
		if byEndpoint[endpoint] == nil {
			byEndpoint[endpoint] = &serviceTools{}
		}
		results[i] = byEndpoint[endpoint]
	}

	// Cover the 25 configured services in two waves without unbounded
	// fan-out for larger custom catalogs.
	const maxConcurrent = 13
	slots := make(chan struct{}, maxConcurrent)
	var wg sync.WaitGroup
	for endpoint, result := range byEndpoint {
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			result.tools, result.err = listTools(ctx, endpoint)
		})
	}
	wg.Wait()
	return results, nil
}

// APIServersCmd lists all known MCP servers and probes for tool counts.
type APIServersCmd struct {
	Probe bool `help:"Connect to each server and count tools" default:"false"`
}

func (c *APIServersCmd) Run(ctx *commands.Context) error {
	if c.Probe {
		if err := ctx.EnsureAuth(); err != nil {
			return err
		}
	}

	servers := config.Servers
	names := make([]string, 0, len(servers))
	for name := range servers {
		names = append(names, name)
	}
	sort.Strings(names)

	if !c.Probe {
		rows := make([]map[string]any, 0, len(names))
		for _, name := range names {
			rows = append(rows, map[string]any{
				"service": name,
				"server":  servers[name],
			})
		}
		return ctx.Output.PrintList("servers", output.APIServerColumns, rows)
	}

	results, err := listServiceTools(ctx, names)
	if err != nil {
		return err
	}
	rows := make([]map[string]any, 0, len(names))
	for i, name := range names {
		tools, err := results[i].tools, results[i].err
		status := "ok"
		switch {
		case err != nil:
			status = "error: " + err.Error()
		case len(tools) == 0:
			status = "no tools"
		}
		rows = append(rows, map[string]any{
			"service": name,
			"server":  servers[name],
			"tools":   len(tools),
			"status":  status,
		})
	}
	return ctx.Output.PrintList("servers", output.APIServerProbeColumns, rows)
}

// APIToolsCmd lists tools for a service, or prints one tool's full definition.
type APIToolsCmd struct {
	Service string `arg:"" help:"Service name (e.g. teams) or gateway server name (e.g. mcp_JiraServer)"`
	Tool    string `arg:"" optional:"" help:"Tool name; prints its full input schema"`
}

func (c *APIToolsCmd) Run(ctx *commands.Context) error {
	_, endpoint, err := resolveEndpoint(c.Service)
	if err != nil {
		return err
	}

	tools, err := listTools(ctx, endpoint)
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
		fmt.Fprintf(ctx.Output.Writer, "No tools found for %s\n", c.Service)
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
	_, endpoint, err := resolveEndpoint(c.Service)
	if err != nil {
		return err
	}

	var args map[string]any
	if err := json.Unmarshal([]byte(c.Args), &args); err != nil {
		return fmt.Errorf("invalid JSON arguments: %w", err)
	}

	action := fmt.Sprintf("call %s on %s", c.Tool, c.Service)
	if ctx.DryRun {
		keys := make([]string, 0, len(args))
		for k := range args {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		return ctx.ValidateDryRun(endpoint, c.Tool, action,
			map[string]any{
				"action":  "api.call",
				"service": c.Service,
				"tool":    c.Tool,
				"argKeys": keys,
			},
			args,
		)
	}

	// Raw calls bypass the per-command guards, so keep the destructive-verb
	// confirmation the regular delete/remove commands require.
	if isDestructiveTool(c.Tool) {
		if err := ctx.Confirm(action); err != nil {
			return err
		}
	}

	data, err := ctx.CallToolData(endpoint, c.Tool, "call "+c.Tool, args)
	if err != nil {
		return err
	}
	return ctx.Output.PrintItem(data)
}

// isDestructiveTool reports whether a tool name starts with a destructive verb
// (deleteListItem, remove_member, DeleteChat).
func isDestructiveTool(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasPrefix(lower, "delete") || strings.HasPrefix(lower, "remove")
}
