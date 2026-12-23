package config

import (
	"fmt"
	"os"
	"strings"
	"time"
)

// SignIn says which sign-in a service's requests carry.
type SignIn int

const (
	// GatewaySignIn is the agent365 gateway token from 'a365 auth login'.
	GatewaySignIn SignIn = iota
	// WorkIQSignIn is a Work IQ token. Work IQ is not behind the gateway: it
	// has its own endpoint, Entra resource, and consent.
	WorkIQSignIn
)

// Service is one MCP server the CLI can call. It is the single place that
// says how a server is named, reached, authorized, and timed.
type Service struct {
	// Name is the service's name in commands, docs, and the schema snapshot.
	Name string
	// Server is the name the server has on its host.
	Server string
	// Aliases are other names accepted for the service.
	Aliases []string
	// SignIn selects the token its requests carry.
	SignIn SignIn
	// Copilot marks servers that run a Copilot model, which can take minutes
	// to start responding.
	Copilot bool
}

// Services lists every configured service.
var Services = []Service{
	{Name: "teams", Server: "mcp_TeamsServer"},
	{Name: "mail", Server: "mcp_MailTools"},
	{Name: "calendar", Server: "mcp_CalendarTools"},
	{Name: "planner", Server: "mcp_PlannerServer"},
	{Name: "sharepoint", Server: "mcp_ODSPRemoteServer"},
	{Name: "word", Server: "mcp_WordServer"},
	{Name: "excel", Server: "mcp_ExcelServer"},
	{Name: "powerpoint", Server: "mcp_PowerPointServer"},
	{Name: "onedrive", Server: "mcp_OneDriveServer"},
	{Name: "copilot", Server: "mcp_M365Copilot", Copilot: true},
	{Name: "me", Server: "mcp_MeServer"},
	{Name: "files", Server: "mcp_FilesServer"},
	{Name: "knowledge", Server: "mcp_KnowledgeTools"},
	{Name: "sp-lists", Server: "mcp_SharePointListsTools"},
	{Name: "dataverse", Server: "mcp_DataverseServer"},
	{Name: "admin", Server: "mcp_Admin365_GraphTools"},
	{Name: "nlweb", Server: "mcp_NLWeb"},
	{Name: "workiq", Server: "WorkIQ", SignIn: WorkIQSignIn, Copilot: true},
	// Discovered via discoverToolServers
	{Name: "websearch", Server: "mcp_WebSearchTools"},
	{Name: "w365", Server: "mcp_W365ComputerUse"},
	{Name: "dasearch", Server: "mcp_DASearch"},
	{Name: "triggers", Server: "mcp_TaskPersonalizationServer", Aliases: []string{"tasks"}},
	{Name: "admin365", Server: "mcp_AdminTools"},
	{Name: "onedrive-remote", Server: "mcp_OneDriveRemoteServer"},
	{Name: "sp-remote", Server: "mcp_SharePointRemoteServer"},
}

// MustService returns a configured service. It panics on an unknown name, so
// command packages that resolve theirs at init fail at startup, not on use.
func MustService(name string) Service {
	for _, s := range Services {
		if s.Name == name {
			return s
		}
	}
	panic(fmt.Sprintf("service %q is not configured", name))
}

// LookupService resolves a service name, alias, or server name (in any case)
// to its configured service. Any other gateway server name, such as
// "mcp_JiraServer" or a tenant's "OOB_<guid>" custom server as listed by
// 'api discover', becomes a service of its own under that name.
func LookupService(name string) (Service, bool) {
	for _, s := range Services {
		if strings.EqualFold(name, s.Name) || strings.EqualFold(name, s.Server) {
			return s, true
		}
		for _, alias := range s.Aliases {
			if strings.EqualFold(name, alias) {
				return s, true
			}
		}
	}
	if !strings.HasPrefix(name, "mcp_") && !IsCustomServer(name) {
		return Service{}, false
	}
	for _, r := range name {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return Service{}, false
		}
	}
	return Service{Name: name, Server: name}, true
}

// IsCustomServer reports whether a gateway server name denotes a tenant's own
// Dataverse server. The gateway marks these only by name.
func IsCustomServer(server string) bool {
	return strings.HasPrefix(server, "OOB_")
}

// Endpoint returns the service's MCP endpoint. Work IQ never goes through g:
// overriding the agent365 gateway must not send it Work IQ tokens.
func (s Service) Endpoint(g Gateway) (string, error) {
	if s.SignIn == WorkIQSignIn {
		if v := strings.TrimSpace(os.Getenv("A365_WORKIQ_ENDPOINT")); v != "" {
			return v, nil
		}
		return DefaultWorkIQEndpoint, nil
	}
	return g.ServerURL(s.Server)
}

// ResponseHeaderTimeout returns how long to wait for the service to start
// responding.
//
// A365_MCP_RESPONSE_HEADER_TIMEOUT overrides the default for all services.
// A365_COPILOT_RESPONSE_HEADER_TIMEOUT overrides it for the Copilot-backed ones.
func (s Service) ResponseHeaderTimeout() time.Duration {
	timeout := DefaultMCPResponseHeaderTimeout
	if s.Copilot {
		timeout = DefaultCopilotResponseHeaderTimeout
	}
	timeout = durationFromEnv("A365_MCP_RESPONSE_HEADER_TIMEOUT", timeout)
	if s.Copilot {
		timeout = durationFromEnv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", timeout)
	}
	return timeout
}

func durationFromEnv(name string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(strings.TrimSpace(os.Getenv(name))); err == nil && d >= 0 {
		return d
	}
	return fallback
}
