package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

const (
	// DefaultBaseURL is the agent365 MCP gateway base URL.
	DefaultBaseURL = "https://agent365.svc.cloud.microsoft/agents/servers/"

	// DefaultAudience is the Entra ID audience for agent365.
	DefaultAudience = "ea9ffc3e-8a23-4a7d-836d-234d7c7565c1"

	// DefaultScope requests all granted scopes.
	DefaultScope = DefaultAudience + "/.default"

	// DefaultAuthority is the multi-tenant login authority.
	DefaultAuthority = "https://login.microsoftonline.com/organizations/v2.0"

	// AuthRecordDir is the directory for cached auth record.
	AuthRecordDir = ".a365"

	// AuthRecordFile is the filename for cached auth record.
	AuthRecordFile = "auth-record.json"

	// DefaultClientID is the default Entra app client ID (VS Code MCP extension).
	DefaultClientID = "aebc6443-996d-45c2-90f0-388ff96faa56"

	// DefaultMCPResponseHeaderTimeout is the default HTTP response-header timeout for MCP requests.
	DefaultMCPResponseHeaderTimeout = 60 * time.Second

	// DefaultCopilotResponseHeaderTimeout is longer because Copilot requests can take longer to start streaming.
	DefaultCopilotResponseHeaderTimeout = 5 * time.Minute

	// ResolvedTenantEnv is an internal process-local override for the concrete
	// tenant used in first-party MCP endpoint paths. It is distinct from
	// A365_TENANT_ID, which may contain an authority alias such as organizations.
	ResolvedTenantEnv = "A365_RESOLVED_TENANT_ID"

	// WorkIQServer is the server name behind the "workiq" service alias. Work
	// IQ is not behind the agent365 gateway: it has its own endpoint, Entra
	// resource, and consent, so it uses a separate sign-in (auth login --workiq).
	WorkIQServer = "WorkIQ"

	// DefaultWorkIQEndpoint is the Work IQ MCP endpoint.
	DefaultWorkIQEndpoint = "https://workiq.svc.cloud.microsoft/mcp"

	// WorkIQResourceID is the Work IQ API's Entra application ID.
	WorkIQResourceID = "fdcc1f02-fc51-4226-8753-f668596af7f7"

	// WorkIQScope is the delegated scope Work IQ advertises in its OAuth
	// protected-resource metadata.
	WorkIQScope = WorkIQResourceID + "/WorkIQAgent.Ask"

	// DefaultWorkIQClientID is Microsoft's public "Work IQ CLI" client, the one
	// its MCP plugins use; tenants enable Work IQ by consenting to it.
	DefaultWorkIQClientID = "ba081686-5d24-4bc6-a0d6-d034ecffed87"

	// WorkIQRedirectPort is the localhost redirect port the Work IQ CLI client
	// is registered with.
	WorkIQRedirectPort = 12798

	// WorkIQAuthRecordFile holds the Work IQ sign-in, kept apart from the
	// agent365 one because it belongs to a different client.
	WorkIQAuthRecordFile = "auth-record-workiq.json"
)

// WorkIQClientID returns the client for 'auth login --workiq':
// A365_WORKIQ_CLIENT_ID when set, else Microsoft's Work IQ CLI app.
func WorkIQClientID() string {
	if v := WorkIQClientIDOverride(); v != "" {
		return v
	}
	return DefaultWorkIQClientID
}

// WorkIQClientIDOverride returns A365_WORKIQ_CLIENT_ID, which pins Work IQ to
// that client's dedicated sign-in instead of trying the regular one first.
func WorkIQClientIDOverride() string {
	return strings.TrimSpace(os.Getenv("A365_WORKIQ_CLIENT_ID"))
}

// IsWorkIQEndpoint reports whether endpoint is the Work IQ MCP endpoint, whose
// requests need the Work IQ token.
func IsWorkIQEndpoint(endpoint string) bool {
	return endpoint != "" && endpoint == ServerEndpoint(WorkIQServer)
}

// Servers maps friendly names to agent365 MCP server names.
var Servers = map[string]string{
	"teams":      "mcp_TeamsServer",
	"mail":       "mcp_MailTools",
	"calendar":   "mcp_CalendarTools",
	"planner":    "mcp_PlannerServer",
	"sharepoint": "mcp_ODSPRemoteServer",
	"word":       "mcp_WordServer",
	"excel":      "mcp_ExcelServer",
	"powerpoint": "mcp_PowerPointServer",
	"onedrive":   "mcp_OneDriveServer",
	"copilot":    "mcp_M365Copilot",
	"me":         "mcp_MeServer",
	"files":      "mcp_FilesServer",
	"knowledge":  "mcp_KnowledgeTools",
	"sp-lists":   "mcp_SharePointListsTools",
	"dataverse":  "mcp_DataverseServer",
	"admin":      "mcp_Admin365_GraphTools",
	"nlweb":      "mcp_NLWeb",
	"workiq":     WorkIQServer,
	// Discovered via discoverToolServers
	"websearch":       "mcp_WebSearchTools",
	"w365":            "mcp_W365ComputerUse",
	"dasearch":        "mcp_DASearch",
	"tasks":           "mcp_TaskPersonalizationServer",
	"admin365":        "mcp_AdminTools",
	"onedrive-remote": "mcp_OneDriveRemoteServer",
	"sp-remote":       "mcp_SharePointRemoteServer",
}

// BaseURL returns the agent365 base URL, allowing override via A365_ENDPOINT env var.
// Always ensures the URL ends with a trailing slash.
func BaseURL() string {
	base := DefaultBaseURL
	if v := os.Getenv("A365_ENDPOINT"); v != "" {
		base = v
	}
	if !strings.HasSuffix(base, "/") {
		base += "/"
	}
	return base
}

// MCPResponseHeaderTimeout returns the HTTP response-header timeout for MCP requests.
//
// A365_MCP_RESPONSE_HEADER_TIMEOUT overrides the default for all services.
// A365_COPILOT_RESPONSE_HEADER_TIMEOUT overrides the Copilot service specifically.
func MCPResponseHeaderTimeout(service string) time.Duration {
	timeout := DefaultMCPResponseHeaderTimeout
	if strings.EqualFold(service, "copilot") {
		timeout = DefaultCopilotResponseHeaderTimeout
	}

	if v := strings.TrimSpace(os.Getenv("A365_MCP_RESPONSE_HEADER_TIMEOUT")); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d >= 0 {
			timeout = d
		}
	}

	if strings.EqualFold(service, "copilot") {
		if v := strings.TrimSpace(os.Getenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT")); v != "" {
			if d, err := time.ParseDuration(v); err == nil && d >= 0 {
				timeout = d
			}
		}
	}

	return timeout
}

// ValidateEndpointURL rejects malformed endpoints and non-loopback plaintext HTTP.
func ValidateEndpointURL(raw string) error {
	if raw == "" {
		return nil
	}

	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("parse endpoint URL: %w", err)
	}
	if u.Scheme == "" || u.Host == "" {
		return fmt.Errorf("endpoint must be an absolute URL")
	}
	if u.Scheme == "https" {
		return nil
	}
	if u.Scheme != "http" {
		return fmt.Errorf("endpoint must use https or loopback http")
	}
	if !isLoopbackHost(u.Hostname()) {
		return fmt.Errorf("non-loopback endpoints must use https")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// Endpoint returns the full URL for a given service name.
func Endpoint(service string) string {
	server, ok := Servers[service]
	if !ok {
		return ""
	}
	return ServerEndpoint(server)
}

// ResolveServer maps a configured service alias, or a raw gateway server name
// such as "mcp_JiraServer" or a tenant's "OOB_<guid>" custom server (as listed
// by api discover --all), to its server name. It returns "" for anything else.
func ResolveServer(nameOrService string) string {
	if server, ok := Servers[nameOrService]; ok {
		return server
	}
	if !strings.HasPrefix(nameOrService, "mcp_") && !strings.HasPrefix(nameOrService, "OOB_") {
		return ""
	}
	for _, r := range nameOrService {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '_' && r != '-' {
			return ""
		}
	}
	return nameOrService
}

// ServerEndpoint returns the MCP endpoint for a gateway server name.
func ServerEndpoint(server string) string {
	if server == WorkIQServer {
		// Work IQ never follows A365_ENDPOINT: that overrides the agent365
		// gateway, which must not receive Work IQ tokens.
		if v := strings.TrimSpace(os.Getenv("A365_WORKIQ_ENDPOINT")); v != "" {
			return v
		}
		return DefaultWorkIQEndpoint
	}

	// Explicit endpoint overrides retain their historical base-URL behavior for
	// local mocks and private gateways.
	if os.Getenv("A365_ENDPOINT") != "" {
		return BaseURL() + server + "/"
	}

	// Agent 365 first-party MCP endpoints are tenant scoped. The tenant is
	// resolved from explicit configuration or the cached authentication record
	// by main before command execution.
	tenantID := strings.TrimSpace(os.Getenv(ResolvedTenantEnv))
	if tenantID == "" {
		tenantID = ResolveEndpointTenantID(os.Getenv("A365_TENANT_ID"), "")
	}
	if tenantID != "" {
		return "https://agent365.svc.cloud.microsoft/agents/tenants/" + url.PathEscape(tenantID) + "/servers/" + server
	}

	// Keep the legacy endpoint as a compatibility fallback for callers that use
	// config.Endpoint outside the authenticated CLI startup path.
	return BaseURL() + server + "/"
}

// ResolveEndpointTenantID chooses a concrete tenant for MCP endpoint routing.
// Authority aliases are valid for authentication but not for tenant-scoped
// Agent 365 endpoint paths, so they fall back to the cached concrete tenant.
func ResolveEndpointTenantID(configured, cached string) string {
	configured = strings.TrimSpace(configured)
	if tenantID, err := uuid.Parse(configured); err == nil {
		return tenantID.String()
	}

	// Tenant-agnostic authority aliases may safely use the concrete directory ID
	// selected during authentication. A configured verified domain must not be
	// paired with a cached ID because the record may belong to another tenant.
	switch strings.ToLower(configured) {
	case "", "common", "organizations", "consumers":
		if tenantID, err := uuid.Parse(strings.TrimSpace(cached)); err == nil {
			return tenantID.String()
		}
	}
	return ""
}

// Authority returns the Entra ID authority URL. If tenantID is set, uses
// the tenant-specific authority; otherwise uses the "organizations" authority.
func Authority(tenantID string) string {
	if tenantID != "" {
		return "https://login.microsoftonline.com/" + tenantID + "/v2.0"
	}
	return DefaultAuthority
}
