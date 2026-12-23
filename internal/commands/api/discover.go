package api

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"time"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/output"
	"github.com/sozercan/a365cli/internal/version"
)

// APIDiscoverCmd discovers available MCP servers from the agent365 gateway.
type APIDiscoverCmd struct {
	All bool `help:"Include per-tenant custom (OOB_*) Dataverse servers, which can number in the thousands"`
}

func (c *APIDiscoverCmd) Run(ctx *commands.Context) error {
	if err := ctx.EnsureAuth(); err != nil {
		return err
	}

	discoverURL, err := ctx.Gateway.DiscoverURL()
	if err != nil {
		return err
	}
	if err := config.ValidateEndpointURL(discoverURL); err != nil {
		return fmt.Errorf("invalid discover endpoint %q: %w", discoverURL, err)
	}

	// Get bearer token
	token, err := ctx.TokenProvider(ctx.Ctx)
	if err != nil {
		return fmt.Errorf("get token: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx.Ctx, http.MethodGet, discoverURL, nil)
	if err != nil {
		return fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", fmt.Sprintf("a365/%s (Go)", version.Version))

	httpClient := &http.Client{Timeout: 30 * time.Second}
	resp, err := httpClient.Do(req)
	if err != nil {
		return fmt.Errorf("discover: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return fmt.Errorf("read response: %w", err)
	}

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d: %s", resp.StatusCode, string(body))
	}

	servers, err := parseCatalog(body)
	if err != nil {
		return err
	}
	return ctx.Output.PrintList("servers", output.APIDiscoverColumns, discoverRows(servers, c.All))
}

// catalogServer is one server in the gateway's catalog.
type catalogServer struct {
	Name     string
	URL      string
	Scope    string
	Audience string
}

// UnmarshalJSON accepts the field names the gateway's catalog versions use.
func (s *catalogServer) UnmarshalJSON(data []byte) error {
	var raw struct {
		MCPServerName       string `json:"mcpServerName"`
		Name                string `json:"name"`
		MCPServerUniqueName string `json:"mcpServerUniqueName"`
		URL                 string `json:"url"`
		Endpoint            string `json:"endpoint"`
		Scope               string `json:"scope"`
		Audience            string `json:"audience"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	*s = catalogServer{
		Name:     cmp.Or(raw.MCPServerName, raw.Name, raw.MCPServerUniqueName),
		URL:      cmp.Or(raw.URL, raw.Endpoint),
		Scope:    raw.Scope,
		Audience: raw.Audience,
	}
	return nil
}

// parseCatalog reads the catalog, which is a list of servers or an object
// holding one.
func parseCatalog(body []byte) ([]catalogServer, error) {
	var servers []catalogServer
	if err := json.Unmarshal(body, &servers); err == nil {
		return servers, nil
	}
	var wrapper struct {
		MCPServers []catalogServer `json:"mcpServers"`
		Servers    []catalogServer `json:"servers"`
		Value      []catalogServer `json:"value"`
	}
	if err := json.Unmarshal(body, &wrapper); err != nil {
		return nil, fmt.Errorf("parse server catalog: %w", err)
	}
	for _, list := range [][]catalogServer{wrapper.MCPServers, wrapper.Servers, wrapper.Value} {
		if list != nil {
			return list, nil
		}
	}
	return nil, errors.New("parse server catalog: the response holds no list of servers")
}

// discoverRows flattens catalog entries, marks the ones already configured
// under a service alias, and hides custom OOB_* servers unless all is set.
func discoverRows(servers []catalogServer, all bool) []map[string]any {
	rows := make([]map[string]any, 0, len(servers))
	for _, s := range servers {
		if !all && config.IsCustomServer(s.Name) {
			continue
		}
		alias := ""
		for _, service := range config.Services {
			if service.Server == s.Name {
				alias = service.Name
			}
		}
		rows = append(rows, map[string]any{
			"name":     s.Name,
			"service":  alias,
			"url":      s.URL,
			"scope":    s.Scope,
			"audience": s.Audience,
		})
	}
	sort.SliceStable(rows, func(i, j int) bool {
		return rows[i]["name"].(string) < rows[j]["name"].(string)
	})
	return rows
}
