package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/alecthomas/kong"

	"github.com/sozercan/a365cli/internal/commands"
	"github.com/sozercan/a365cli/internal/config"
)

func TestCommandScope(t *testing.T) {
	children := func(args ...string) []*kong.Node {
		return kong.Must(&CLI{}, kong.Vars{"version": "test"}, commandScope(args)).Model.Children
	}
	full := parse(t).Model.Children
	for _, cmd := range full {
		if cmd.Name == "completion" {
			continue
		}
		for _, name := range append([]string{cmd.Name}, cmd.Aliases...) {
			if got := children(name); len(got) != 1 || got[0].Name != cmd.Name {
				t.Errorf("%s: expected only the %s subtree", name, cmd.Name)
			}
		}
	}
	for _, args := range [][]string{
		nil, {"--help"}, {"-V"}, {"mai"}, {"completion", "bash"},
		{"--tenant-id", "mail", "config", "path"},
	} {
		if len(children(args...)) != len(full) {
			t.Errorf("%q needs the full command tree", args)
		}
	}
}

func TestScopedParse(t *testing.T) {
	t.Setenv("A365_OUTPUT", "tsv")
	t.Setenv("A365_TENANT_ID", "contoso.com")
	for _, tt := range []struct {
		args   []string
		output string // empty for invalid commands
	}{
		{[]string{"config", "path"}, "tsv"},
		{[]string{"email", "send", "alice@contoso.com", "--subject=test", "--body=hello", "--dry-run"}, "tsv"},
		{[]string{"teams", "channels", "list", "id", "-o", "json"}, "json"},
		{[]string{"mail", "send"}, ""},
		{[]string{"mail", "send", "alice@contoso.com", "--subject=test", "--body=hello", "--bcc", ""}, ""},
		{[]string{"teams", "channels", "lst"}, ""},
		{[]string{"config", "path", "--bogus"}, ""},
	} {
		var cli CLI
		p := kong.Must(&cli, kong.Name("a365"), kong.Vars{"version": "test"}, commandScope(tt.args))
		got, err := p.Parse(tt.args)
		want, wantErr := parse(t).Parse(tt.args)
		if tt.output == "" {
			if err == nil || wantErr == nil || err.Error() != wantErr.Error() {
				t.Errorf("%q: got %v, want rejection as in full parser (%v)", tt.args, err, wantErr)
			}
			continue
		}
		if err != nil || wantErr != nil {
			t.Errorf("%q: parse failed: scoped %v, full %v", tt.args, err, wantErr)
			continue
		}
		if got.Command() != want.Command() {
			t.Errorf("%q: got %q, want %q", tt.args, got.Command(), want.Command())
		}
		if cli.Output != tt.output || cli.TenantID != "contoso.com" {
			t.Errorf("%q: got output %q, tenant %q", tt.args, cli.Output, cli.TenantID)
		}
	}
}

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
