package api

import "testing"

func TestDiscoverURL(t *testing.T) {
	tests := []struct {
		name    string
		baseURL string
		want    string
		wantErr bool
	}{
		{
			name:    "servers suffix",
			baseURL: "https://example.com/agents/servers/",
			want:    "https://example.com/agents/discoverToolServers",
		},
		{
			name:    "agents suffix",
			baseURL: "https://example.com/agents/",
			want:    "https://example.com/agents/discoverToolServers",
		},
		{
			name:    "servers no trailing slash",
			baseURL: "https://example.com/agents/servers",
			want:    "https://example.com/agents/discoverToolServers",
		},
		{
			name:    "agents no trailing slash",
			baseURL: "https://example.com/agents",
			want:    "https://example.com/agents/discoverToolServers",
		},
		{
			name:    "invalid server endpoint",
			baseURL: "https://example.com/agents/servers/mcp_TeamsServer/",
			wantErr: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := discoverURL(tt.baseURL)
			if (err != nil) != tt.wantErr {
				t.Fatalf("discoverURL(%q) error = %v, wantErr %v", tt.baseURL, err, tt.wantErr)
			}
			if got != tt.want {
				t.Fatalf("discoverURL(%q) = %q, want %q", tt.baseURL, got, tt.want)
			}
		})
	}
}

func TestDiscoverRowsHidesCustomServersAndMarksConfigured(t *testing.T) {
	servers := []map[string]any{
		{"mcpServerName": "OOB_0001", "scope": "McpServers.DataverseCustom.All"},
		{"mcpServerName": "mcp_MailTools", "url": "https://example.com/mail", "audience": "aud"},
		{"mcpServerName": "mcp_JiraServer", "scope": "Jira"},
	}

	rows := discoverRows(servers, false)
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2 (OOB_ hidden): %v", len(rows), rows)
	}
	if rows[0]["name"] != "mcp_JiraServer" || rows[0]["service"] != "" {
		t.Errorf("unconfigured server row = %v", rows[0])
	}
	if rows[1]["name"] != "mcp_MailTools" || rows[1]["service"] != "mail" {
		t.Errorf("configured server row = %v", rows[1])
	}

	if all := discoverRows(servers, true); len(all) != 3 {
		t.Errorf("--all rows = %d, want 3", len(all))
	}
}
