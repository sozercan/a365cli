package config

import (
	"testing"
	"time"
)

func TestBaseURL_Default(t *testing.T) {
	t.Setenv("A365_ENDPOINT", "")

	got := BaseURL()
	if got != DefaultBaseURL {
		t.Errorf("BaseURL() = %q, want %q", got, DefaultBaseURL)
	}
}

func TestBaseURL_Override(t *testing.T) {
	t.Setenv("A365_ENDPOINT", "https://custom.example.com/")

	got := BaseURL()
	want := "https://custom.example.com/"
	if got != want {
		t.Errorf("BaseURL() = %q, want %q", got, want)
	}
}

func TestEndpoint(t *testing.T) {
	t.Setenv("A365_ENDPOINT", "")
	t.Setenv("A365_TENANT_ID", "")
	t.Setenv(ResolvedTenantEnv, "")

	tests := []struct {
		service string
		want    string
	}{
		{"teams", DefaultBaseURL + "mcp_TeamsServer/"},
		{"mail", DefaultBaseURL + "mcp_MailTools/"},
		{"calendar", DefaultBaseURL + "mcp_CalendarTools/"},
		{"planner", DefaultBaseURL + "mcp_PlannerServer/"},
		{"sharepoint", DefaultBaseURL + "mcp_ODSPRemoteServer/"},
		{"onedrive", DefaultBaseURL + "mcp_OneDriveServer/"},
		{"copilot", DefaultBaseURL + "mcp_M365Copilot/"},
	}
	for _, tt := range tests {
		t.Run(tt.service, func(t *testing.T) {
			got := Endpoint(tt.service)
			if got != tt.want {
				t.Errorf("Endpoint(%q) = %q, want %q", tt.service, got, tt.want)
			}
		})
	}
}

func TestEndpoint_TenantScoped(t *testing.T) {
	t.Setenv("A365_ENDPOINT", "")
	t.Setenv("A365_TENANT_ID", "00000000-0000-0000-0000-000000000000")
	t.Setenv(ResolvedTenantEnv, "")

	got := Endpoint("mail")
	want := "https://agent365.svc.cloud.microsoft/agents/tenants/00000000-0000-0000-0000-000000000000/servers/mcp_MailTools"
	if got != want {
		t.Fatalf("Endpoint(\"mail\") = %q, want %q", got, want)
	}
}

func TestEndpoint_OverrideWinsOverTenant(t *testing.T) {
	t.Setenv("A365_ENDPOINT", "https://custom.example.com/agents/servers/")
	t.Setenv("A365_TENANT_ID", "00000000-0000-0000-0000-000000000000")
	t.Setenv(ResolvedTenantEnv, "")

	got := Endpoint("mail")
	want := "https://custom.example.com/agents/servers/mcp_MailTools/"
	if got != want {
		t.Fatalf("Endpoint(\"mail\") = %q, want %q", got, want)
	}
}

func TestEndpoint_ResolvedTenantOverridesAuthorityAlias(t *testing.T) {
	t.Setenv("A365_ENDPOINT", "")
	t.Setenv("A365_TENANT_ID", "organizations")
	t.Setenv(ResolvedTenantEnv, "00000000-0000-0000-0000-000000000000")

	got := Endpoint("mail")
	want := "https://agent365.svc.cloud.microsoft/agents/tenants/00000000-0000-0000-0000-000000000000/servers/mcp_MailTools"
	if got != want {
		t.Fatalf("Endpoint(\"mail\") = %q, want %q", got, want)
	}
}

func TestResolveEndpointTenantID(t *testing.T) {
	tests := []struct {
		name       string
		configured string
		cached     string
		want       string
	}{
		{name: "configured concrete", configured: "00000000-0000-0000-0000-000000000001", cached: "00000000-0000-0000-0000-000000000002", want: "00000000-0000-0000-0000-000000000001"},
		{name: "empty uses cached", cached: "00000000-0000-0000-0000-000000000002", want: "00000000-0000-0000-0000-000000000002"},
		{name: "organizations uses cached", configured: "organizations", cached: "00000000-0000-0000-0000-000000000002", want: "00000000-0000-0000-0000-000000000002"},
		{name: "common uses cached", configured: "COMMON", cached: "00000000-0000-0000-0000-000000000002", want: "00000000-0000-0000-0000-000000000002"},
		{name: "verified domain rejects unrelated cached directory ID", configured: "contoso.onmicrosoft.com", cached: "00000000-0000-0000-0000-000000000002", want: ""},
		{name: "verified domain without cached directory ID", configured: "contoso.onmicrosoft.com", want: ""},
		{name: "alias without cache", configured: "consumers", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ResolveEndpointTenantID(tt.configured, tt.cached); got != tt.want {
				t.Fatalf("ResolveEndpointTenantID(%q, %q) = %q, want %q", tt.configured, tt.cached, got, tt.want)
			}
		})
	}
}

func TestEndpoint_Unknown(t *testing.T) {
	got := Endpoint("nonexistent-service")
	if got != "" {
		t.Errorf("Endpoint('nonexistent-service') = %q, want empty string", got)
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

func TestServers_HasExpectedKeys(t *testing.T) {
	expected := []string{
		"teams", "mail", "calendar", "planner", "sharepoint",
		"word", "excel", "powerpoint", "onedrive", "copilot",
		"me", "files", "knowledge", "sp-lists", "dataverse",
		"admin", "nlweb",
	}
	for _, key := range expected {
		if _, ok := Servers[key]; !ok {
			t.Errorf("Servers map missing expected key %q", key)
		}
	}
}

func TestMCPResponseHeaderTimeout(t *testing.T) {
	t.Setenv("A365_MCP_RESPONSE_HEADER_TIMEOUT", "")
	t.Setenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", "")

	if got := MCPResponseHeaderTimeout(""); got != DefaultMCPResponseHeaderTimeout {
		t.Fatalf(`MCPResponseHeaderTimeout("") = %v, want %v`, got, DefaultMCPResponseHeaderTimeout)
	}
	if got := MCPResponseHeaderTimeout("copilot"); got != DefaultCopilotResponseHeaderTimeout {
		t.Fatalf(`MCPResponseHeaderTimeout("copilot") = %v, want %v`, got, DefaultCopilotResponseHeaderTimeout)
	}

	t.Setenv("A365_MCP_RESPONSE_HEADER_TIMEOUT", "90s")
	if got := MCPResponseHeaderTimeout(""); got != 90*time.Second {
		t.Fatalf("global override = %v, want %v", got, 90*time.Second)
	}
	if got := MCPResponseHeaderTimeout("copilot"); got != 90*time.Second {
		t.Fatalf("global override for copilot = %v, want %v", got, 90*time.Second)
	}

	t.Setenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", "3m")
	if got := MCPResponseHeaderTimeout("copilot"); got != 3*time.Minute {
		t.Fatalf("copilot override = %v, want %v", got, 3*time.Minute)
	}

	t.Setenv("A365_MCP_RESPONSE_HEADER_TIMEOUT", "invalid")
	t.Setenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", "invalid")
	if got := MCPResponseHeaderTimeout(""); got != DefaultMCPResponseHeaderTimeout {
		t.Fatalf("invalid global override should fall back to default, got %v", got)
	}
	if got := MCPResponseHeaderTimeout("copilot"); got != DefaultCopilotResponseHeaderTimeout {
		t.Fatalf("invalid copilot override should fall back to default, got %v", got)
	}

	t.Setenv("A365_COPILOT_RESPONSE_HEADER_TIMEOUT", "0")
	if got := MCPResponseHeaderTimeout("copilot"); got != 0 {
		t.Fatalf("copilot zero override = %v, want 0", got)
	}
}

func TestResolveServer(t *testing.T) {
	tests := map[string]string{
		"mail":             "mcp_MailTools",
		"mcp_JiraServer":   "mcp_JiraServer",
		"mcp_D365CX_Sales": "mcp_D365CX_Sales",
		"OOB_00000000-0000-0000-0000-000000000000": "OOB_00000000-0000-0000-0000-000000000000",
		"OOB_x/../servers":                         "",
		"unknown":                                  "",
		"mcp_Bad/../servers":                       "",
		"mcp_Query?x=1":                            "",
		"JiraServer":                               "",
	}
	for in, want := range tests {
		if got := ResolveServer(in); got != want {
			t.Errorf("ResolveServer(%q) = %q, want %q", in, got, want)
		}
	}
}

// A365_ENDPOINT overrides the agent365 gateway only; Work IQ must never be
// routed there, or the gateway would receive Work IQ tokens.
func TestWorkIQEndpointIgnoresGatewayOverride(t *testing.T) {
	t.Setenv("A365_ENDPOINT", "https://private-gateway.example.com/agents/servers/")
	t.Setenv("A365_WORKIQ_ENDPOINT", "")
	if got := Endpoint("workiq"); got != DefaultWorkIQEndpoint {
		t.Errorf("Endpoint(workiq) = %q, want %q", got, DefaultWorkIQEndpoint)
	}
	if IsWorkIQEndpoint(Endpoint("mail")) {
		t.Error("a gateway endpoint must not be treated as Work IQ")
	}
	t.Setenv("A365_WORKIQ_ENDPOINT", "https://workiq.example.com/mcp")
	if got := Endpoint("workiq"); got != "https://workiq.example.com/mcp" {
		t.Errorf("Endpoint(workiq) = %q, want the A365_WORKIQ_ENDPOINT override", got)
	}
}
