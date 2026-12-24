package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

const testDirectory = "00000000-0000-0000-0000-000000000001"

// writeLogin saves a login the way 'auth login' does. requestedTenant is the
// tenant it asked for; empty leaves it unrecorded, as older versions did.
func writeLogin(t *testing.T, requestedTenant string) {
	t.Helper()
	dir := filepath.Join(os.Getenv("HOME"), config.Dir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	record := `{"authority":"https://login.microsoftonline.com","clientId":"c","homeAccountId":"h","tenantId":"` + testDirectory + `","username":"alice@contoso.com","version":"1.0"`
	if requestedTenant != "" {
		record += `,"a365":{"requestedTenant":"` + requestedTenant + `"}`
	}
	if err := os.WriteFile(filepath.Join(dir, config.AuthRecordFile), []byte(record+"}"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestResolveGateway(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	if got := resolveGateway("", "", ""); got != (config.Gateway{}) {
		t.Errorf("without a login: %+v, want nothing known", got)
	}

	writeLogin(t, "contoso.com")
	for name, tt := range map[string]struct {
		override, configured, tenant string
		want                         config.Gateway
	}{
		"follows the login":           {want: config.Gateway{DirectoryID: testDirectory}},
		"domain that was signed in":   {tenant: "contoso.com", want: config.Gateway{DirectoryID: testDirectory}},
		"another domain":              {tenant: "fabrikam.com"},
		"configured endpoint":         {configured: "https://a.example.com/", want: config.Gateway{ServersURL: "https://a.example.com/", DirectoryID: testDirectory}},
		"invalid configured endpoint": {configured: "http://a.example.com/", want: config.Gateway{DirectoryID: testDirectory}},
		"override wins":               {override: "https://b.example.com/", configured: "https://a.example.com/", want: config.Gateway{ServersURL: "https://b.example.com/", DirectoryID: testDirectory}},
	} {
		if got := resolveGateway(tt.override, tt.configured, tt.tenant); got != tt.want {
			t.Errorf("%s: %+v, want %+v", name, got, tt.want)
		}
	}
}

// Commands need the sign-in of the service they call, no other, and hear about
// a missing one before anything else.
func TestCommandsRequireTheirServicesSignIn(t *testing.T) {
	server := newContractServer(t)
	noGateway := func(ctx *commands.Context) { ctx.Gateway = config.Gateway{}; delete(ctx.Tokens, config.GatewaySignIn) }

	for _, line := range [][]string{
		{"teams", "list"},
		{"teams", "list", "--dry-run"},
		{"mail", "send-draft", "m"},
		{"mail", "delete", "m"}, // before being asked to confirm
		{"api", "servers", "--probe"},
		{"api", "coverage", "mail"},
	} {
		if _, _, err := server.run(t, line, noGateway); err == nil || !strings.Contains(err.Error(), "'a365 auth login'") || errors.Is(err, config.ErrNoDirectory) {
			t.Errorf("%q without a sign-in: err = %v, want to be told to sign in", line, err)
		}
	}
	for _, line := range [][]string{
		{"workiq", "agents"},
		{"api", "tools", "workiq"},
		{"api", "call", "WorkIQ", "list_agents"},
		{"api", "coverage", "workiq"},
		{"api", "servers"},
	} {
		if _, _, err := server.run(t, line, noGateway); err != nil {
			t.Errorf("%q without a gateway sign-in: %v", line, err)
		}
	}
}
