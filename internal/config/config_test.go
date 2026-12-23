package config

import (
	"errors"
	"strings"
	"testing"
	"time"
)

const (
	directoryA = "00000000-0000-0000-0000-000000000001"
	directoryB = "00000000-0000-0000-0000-000000000002"
)

func TestServiceEndpoint(t *testing.T) {
	mail := MustService("mail")
	tests := []struct {
		name    string
		gateway Gateway
		want    string
		wantErr error
	}{
		{name: "directory", gateway: Gateway{DirectoryID: directoryA}, want: "https://agent365.svc.cloud.microsoft/agents/tenants/" + directoryA + "/servers/mcp_MailTools"},
		{name: "other gateway", gateway: Gateway{ServersURL: "https://custom.example.com/agents/servers/", DirectoryID: directoryA}, want: "https://custom.example.com/agents/servers/mcp_MailTools/"},
		{name: "other gateway, no trailing slash", gateway: Gateway{ServersURL: "https://custom.example.com"}, want: "https://custom.example.com/mcp_MailTools/"},
		{name: "directory unknown", wantErr: ErrNoDirectory},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := mail.Endpoint(tt.gateway)
			if got != tt.want || !errors.Is(err, tt.wantErr) {
				t.Fatalf("Endpoint() = %q, %v; want %q, %v", got, err, tt.want, tt.wantErr)
			}
		})
	}
}

func TestGatewayDiscoverURL(t *testing.T) {
	tests := map[string]string{
		"":                                    "https://agent365.svc.cloud.microsoft/agents/discoverToolServers",
		"https://example.com/agents/servers/": "https://example.com/agents/discoverToolServers",
		"https://example.com/agents/servers":  "https://example.com/agents/discoverToolServers",
		"https://example.com/agents/":         "https://example.com/agents/discoverToolServers",
		"https://example.com/agents":          "https://example.com/agents/discoverToolServers",
		"http://localhost:8080/servers/":      "http://localhost:8080/discoverToolServers",
		"https://example.com/agents/servers/mcp_TeamsServer/": "",
	}
	for servers, want := range tests {
		got, err := Gateway{ServersURL: servers}.DiscoverURL()
		if got != want || (err != nil) != (want == "") {
			t.Errorf("DiscoverURL(%q) = %q, %v; want %q", servers, got, err, want)
		}
	}
}

func TestResolveDirectoryID(t *testing.T) {
	tests := []struct {
		name                               string
		configured, loginTenant, directory string
		want                               string
	}{
		{name: "a GUID is the directory", configured: directoryA, directory: directoryB, want: directoryA},
		{name: "no setting follows the login", directory: directoryB, want: directoryB},
		{name: "organizations follows the login", configured: "organizations", directory: directoryB, want: directoryB},
		{name: "common follows the login", configured: "COMMON", directory: directoryB, want: directoryB},
		{name: "the domain signed in to", configured: "Contoso.onmicrosoft.com", loginTenant: "contoso.onmicrosoft.com", directory: directoryB, want: directoryB},
		{name: "another domain", configured: "fabrikam.com", loginTenant: "contoso.onmicrosoft.com", directory: directoryB},
		{name: "a domain, with an older login that recorded none", configured: "contoso.onmicrosoft.com", directory: directoryB},
		{name: "alias without a login", configured: "consumers"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveDirectoryID(tt.configured, tt.loginTenant, tt.directory); got != tt.want {
				t.Fatalf("ResolveDirectoryID(%q, %q, %q) = %q, want %q", tt.configured, tt.loginTenant, tt.directory, got, tt.want)
			}
		})
	}
}

func TestValidateEndpointURL(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{name: "empty", raw: "", wantErr: false},
		{name: "https", raw: "https://example.com/agents/servers/", wantErr: false},
		{name: "localhost http", raw: "http://127.0.0.1:8080/", wantErr: false},
		{name: "non-loopback http", raw: "http://example.com/agents/servers/", wantErr: true},
		{name: "relative", raw: "/agents/servers/", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := ValidateEndpointURL(tt.raw)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateEndpointURL(%q) error = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}
		})
	}
}

func TestAuthority_Default(t *testing.T) {
	got := Authority("")
	if got != DefaultAuthority {
		t.Errorf("Authority('') = %q, want %q", got, DefaultAuthority)
	}
}

func TestAuthority_WithTenant(t *testing.T) {
	tenantID := "contoso.onmicrosoft.com"
	got := Authority(tenantID)
	want := "https://login.microsoftonline.com/contoso.onmicrosoft.com/v2.0"
	if got != want {
		t.Errorf("Authority(%q) = %q, want %q", tenantID, got, want)
	}
}

// Names, aliases, and server names share one namespace, so none may repeat.
func TestServiceNamesAreUnique(t *testing.T) {
	owner := map[string]string{}
	for _, service := range Services {
		for _, name := range append([]string{service.Name, service.Server}, service.Aliases...) {
			key := strings.ToLower(name)
			if other, taken := owner[key]; taken && other != service.Name {
				t.Errorf("%q names both %s and %s", name, other, service.Name)
			}
			owner[key] = service.Name
		}
	}
}

func TestServiceResponseHeaderTimeout(t *testing.T) {
	t.Setenv("A365_MCP_RESPONSE_HEADER_TIMEOUT", "")
	t.Setenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", "")
	check := func(what string, wantTeams, wantCopilot time.Duration) {
		t.Helper()
		for name, want := range map[string]time.Duration{"teams": wantTeams, "copilot": wantCopilot, "workiq": wantCopilot} {
			if got := MustService(name).ResponseHeaderTimeout(); got != want {
				t.Errorf("%s: %s timeout = %v, want %v", what, name, got, want)
			}
		}
	}

	check("defaults", DefaultMCPResponseHeaderTimeout, DefaultCopilotResponseHeaderTimeout)
	t.Setenv("A365_MCP_RESPONSE_HEADER_TIMEOUT", "90s")
	check("general override", 90*time.Second, 90*time.Second)
	t.Setenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", "3m")
	check("Copilot override", 90*time.Second, 3*time.Minute)
	t.Setenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", "0")
	check("no Copilot timeout", 90*time.Second, 0)
	t.Setenv("A365_MCP_RESPONSE_HEADER_TIMEOUT", "invalid")
	t.Setenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", "invalid")
	check("invalid overrides", DefaultMCPResponseHeaderTimeout, DefaultCopilotResponseHeaderTimeout)
}

func TestLookupService(t *testing.T) {
	// However a configured service is named, it is that service.
	for query, want := range map[string]string{
		"mail": "mail", "mcp_MailTools": "mail", "Mail": "mail",
		"triggers": "triggers", "tasks": "triggers",
		"workiq": "workiq", "WorkIQ": "workiq",
	} {
		if got, ok := LookupService(query); !ok || got.Name != want {
			t.Errorf("LookupService(%q) = %q, %v; want %q", query, got.Name, ok, want)
		}
	}
	for _, server := range []string{"mcp_JiraServer", "mcp_D365CX_Sales", "OOB_" + directoryA} {
		if got, ok := LookupService(server); !ok || got.Name != server || got.Server != server {
			t.Errorf("LookupService(%q) = %+v, %v; want a service of its own", server, got, ok)
		}
	}
	for _, query := range []string{"unknown", "JiraServer", "OOB_x/../servers", "mcp_Bad/../servers", "mcp_Query?x=1", ""} {
		if got, ok := LookupService(query); ok {
			t.Errorf("LookupService(%q) = %+v, want no service", query, got)
		}
	}
}

// Another gateway replaces the agent365 one only; Work IQ must never be routed
// there, or that gateway would receive Work IQ tokens.
func TestWorkIQEndpointIgnoresGateway(t *testing.T) {
	workIQ, gateway := MustService("workiq"), Gateway{ServersURL: "https://private-gateway.example.com/agents/servers/"}
	t.Setenv("A365_WORKIQ_ENDPOINT", "")
	if got, err := workIQ.Endpoint(gateway); err != nil || got != DefaultWorkIQEndpoint {
		t.Errorf("Endpoint() = %q, %v; want %q", got, err, DefaultWorkIQEndpoint)
	}
	t.Setenv("A365_WORKIQ_ENDPOINT", "https://workiq.example.com/mcp")
	if got, err := workIQ.Endpoint(gateway); err != nil || got != "https://workiq.example.com/mcp" {
		t.Errorf("Endpoint() = %q, %v; want the A365_WORKIQ_ENDPOINT override", got, err)
	}
}
