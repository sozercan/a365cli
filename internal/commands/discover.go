package commands

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// APIDiscoverCmd discovers available MCP servers from the agent365 gateway.
type APIDiscoverCmd struct {
	All bool `help:"Include per-tenant custom (OOB_*) Dataverse servers, which can number in the thousands"`
}

// discoverTimeout bounds the whole request, retries and response included.
var discoverTimeout = 30 * time.Second

func (c *APIDiscoverCmd) Run(ctx *Context) error {
	tokens, err := ctx.tokens(config.GatewaySignIn)
	if err != nil {
		return err
	}
	url, err := ctx.Gateway.DiscoverURL()
	if err != nil {
		return err
	}
	deadline, cancel := context.WithTimeout(ctx.Ctx, discoverTimeout)
	defer cancel()
	body, err := mcp.NewClient(url, tokens, discoverTimeout).Get(deadline)
	if err != nil {
		return fmt.Errorf("discover: %w", err)
	}
	servers, err := parseCatalog(body)
	if err != nil {
		return err
	}
	return ctx.Output.PrintList(output.DiscoveredServers, discoverRows(servers, c.All))
}

// catalogServer is one server in the gateway's catalog, whose versions name
// its fields differently.
type catalogServer struct {
	MCPServerName       string `json:"mcpServerName"`
	Name                string `json:"name"`
	MCPServerUniqueName string `json:"mcpServerUniqueName"`
	URL                 string `json:"url"`
	Endpoint            string `json:"endpoint"`
	Scope               string `json:"scope"`
	Audience            string `json:"audience"`
}

func (s catalogServer) name() string { return cmp.Or(s.MCPServerName, s.Name, s.MCPServerUniqueName) }

// parseCatalog reads the catalog, which is a list of servers or an object
// holding one.
func parseCatalog(body []byte) ([]catalogServer, error) {
	var servers []catalogServer
	if json.Unmarshal(body, &servers) == nil {
		return servers, nil
	}
	var lists map[string]json.RawMessage
	if err := json.Unmarshal(body, &lists); err != nil {
		return nil, fmt.Errorf("parse server catalog: %w", err)
	}
	for _, name := range []string{"mcpServers", "servers", "value"} {
		if json.Unmarshal(lists[name], &servers) == nil && servers != nil {
			return servers, nil
		}
	}
	return nil, errors.New("parse server catalog: the response holds no list of servers")
}

// discoverRows lists catalog entries by name, marks the ones already configured
// as a service, and hides custom OOB_* servers unless all is set.
func discoverRows(servers []catalogServer, all bool) []object {
	aliases := map[string]string{}
	for _, service := range config.Services {
		aliases[service.Server] = service.Name
	}
	slices.SortStableFunc(servers, func(a, b catalogServer) int { return strings.Compare(a.name(), b.name()) })
	var rows []object
	for _, s := range servers {
		if all || !config.IsCustomServer(s.name()) {
			rows = append(rows, object{"name": s.name(), "service": aliases[s.name()], "url": cmp.Or(s.URL, s.Endpoint), "scope": s.Scope, "audience": s.Audience})
		}
	}
	return rows
}
