package api

import "testing"

func TestParseCatalog(t *testing.T) {
	const entry = `{"mcpServerName":"mcp_MailTools","url":"https://example.com/mail","scope":"Mail","audience":"aud"}`
	want := catalogServer{Name: "mcp_MailTools", URL: "https://example.com/mail", Scope: "Mail", Audience: "aud"}
	for _, body := range []string{
		`[` + entry + `]`,
		`{"mcpServers":[` + entry + `]}`,
		`{"servers":[` + entry + `]}`,
		`{"value":[{"name":"mcp_MailTools","endpoint":"https://example.com/mail","scope":"Mail","audience":"aud"}]}`,
	} {
		if got, err := parseCatalog([]byte(body)); err != nil || len(got) != 1 || got[0] != want {
			t.Errorf("parseCatalog(%s) = %+v, %v", body, got, err)
		}
	}
	for _, body := range []string{`{"error":"x"}`, `not json`} {
		if got, err := parseCatalog([]byte(body)); err == nil {
			t.Errorf("parseCatalog(%s) = %+v, want an error", body, got)
		}
	}
}

func TestDiscoverRowsHidesCustomServersAndMarksConfigured(t *testing.T) {
	servers := []catalogServer{
		{Name: "OOB_0001", Scope: "McpServers.DataverseCustom.All"},
		{Name: "mcp_MailTools", URL: "https://example.com/mail", Audience: "aud"},
		{Name: "mcp_JiraServer", Scope: "Jira"},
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
