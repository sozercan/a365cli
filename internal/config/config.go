package config

import (
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
	"time"
)

const (
	// gatewayRoot is Microsoft's agent365 MCP gateway.
	gatewayRoot = "https://agent365.svc.cloud.microsoft/agents/"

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

// Authority returns the Entra ID authority URL. If tenantID is set, uses
// the tenant-specific authority; otherwise uses the "organizations" authority.
func Authority(tenantID string) string {
	if tenantID != "" {
		return "https://login.microsoftonline.com/" + tenantID + "/v2.0"
	}
	return DefaultAuthority
}
