package config

import (
	"cmp"
	"regexp"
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
	// Alias is another name accepted for the service.
	Alias string
	// SignIn selects the token its requests carry.
	SignIn SignIn
	// Copilot marks servers that run a Copilot model, which can take minutes
	// to start responding.
	Copilot bool
}

// The services that code refers to. Others are named by their command.
var (
	Copilot        = Service{Name: "copilot", Server: "mcp_M365Copilot", Copilot: true}
	DASearch       = Service{Name: "dasearch", Server: "mcp_DASearch"}
	OneDriveRemote = Service{Name: "onedrive-remote", Server: "mcp_OneDriveRemoteServer"}
	WorkIQ         = Service{Name: "workiq", Server: "WorkIQ", SignIn: WorkIQSignIn, Copilot: true}
)

// Services lists every configured service, by name.
var Services = []Service{
	{Name: "admin", Server: "mcp_Admin365_GraphTools"},
	{Name: "admin365", Server: "mcp_AdminTools"},
	{Name: "calendar", Server: "mcp_CalendarTools"},
	Copilot,
	DASearch,
	{Name: "dataverse", Server: "mcp_DataverseServer"},
	{Name: "excel", Server: "mcp_ExcelServer"},
	{Name: "files", Server: "mcp_FilesServer"},
	{Name: "knowledge", Server: "mcp_KnowledgeTools"},
	{Name: "mail", Server: "mcp_MailTools"},
	{Name: "me", Server: "mcp_MeServer"},
	{Name: "nlweb", Server: "mcp_NLWeb"},
	{Name: "onedrive", Server: "mcp_OneDriveServer"},
	OneDriveRemote,
	{Name: "planner", Server: "mcp_PlannerServer"},
	{Name: "powerpoint", Server: "mcp_PowerPointServer"},
	{Name: "sharepoint", Server: "mcp_ODSPRemoteServer"},
	{Name: "sp-lists", Server: "mcp_SharePointListsTools"},
	{Name: "sp-remote", Server: "mcp_SharePointRemoteServer"},
	{Name: "teams", Server: "mcp_TeamsServer"},
	{Name: "triggers", Server: "mcp_TaskPersonalizationServer", Alias: "tasks"},
	{Name: "w365", Server: "mcp_W365ComputerUse"},
	{Name: "websearch", Server: "mcp_WebSearchTools"},
	{Name: "word", Server: "mcp_WordServer"},
	WorkIQ,
}

var gatewayServerName = regexp.MustCompile(`^(mcp_|OOB_)[A-Za-z0-9_-]*$`)

// LookupService resolves a service name, alias, or server name (in any case)
// to its configured service. Any other gateway server name, such as
// "mcp_JiraServer" or a tenant's "OOB_<guid>" custom server as listed by
// 'api discover', becomes a service of its own under that name.
func LookupService(name string) (Service, bool) {
	for _, s := range Services {
		if name != "" && (strings.EqualFold(name, s.Name) || strings.EqualFold(name, s.Server) || strings.EqualFold(name, s.Alias)) {
			return s, true
		}
	}
	return Service{Name: name, Server: name}, gatewayServerName.MatchString(name)
}

// IsCustomServer reports whether a gateway server name denotes a tenant's own
// Dataverse server. The gateway marks these only by name.
func IsCustomServer(server string) bool { return strings.HasPrefix(server, "OOB_") }

// Endpoint returns the service's MCP endpoint. Work IQ never goes through g:
// overriding the agent365 gateway must not send it Work IQ tokens.
func (s Service) Endpoint(g Gateway) (string, error) {
	if s.SignIn == WorkIQSignIn {
		return cmp.Or(trimmedEnv("A365_WORKIQ_ENDPOINT"), workIQEndpoint), nil
	}
	return g.ServerURL(s.Server)
}

// ResponseHeaderTimeout returns how long to wait for the service to start
// responding.
//
// A365_MCP_RESPONSE_HEADER_TIMEOUT overrides the default for all services.
// A365_COPILOT_RESPONSE_HEADER_TIMEOUT overrides it for the Copilot-backed ones.
func (s Service) ResponseHeaderTimeout() time.Duration {
	if s.Copilot {
		return durationFromEnv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT",
			durationFromEnv("A365_MCP_RESPONSE_HEADER_TIMEOUT", 5*time.Minute))
	}
	return durationFromEnv("A365_MCP_RESPONSE_HEADER_TIMEOUT", time.Minute)
}

func durationFromEnv(name string, fallback time.Duration) time.Duration {
	if d, err := time.ParseDuration(trimmedEnv(name)); err == nil && d >= 0 {
		return d
	}
	return fallback
}
