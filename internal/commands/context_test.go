package commands

import (
	"testing"

	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
)

func TestClientLogging(t *testing.T) {
	for _, verbose := range []bool{false, true} {
		ctx := &Context{
			Verbose: verbose,
			Gateway: config.Gateway{ServersURL: "http://localhost"},
			Tokens:  map[config.SignIn]mcp.TokenProvider{config.GatewaySignIn: staticToken("gateway")},
		}
		client, err := ctx.client(service("teams"))
		if err != nil {
			t.Fatal(err)
		}
		if enabled := client.Log != nil; enabled != verbose {
			t.Errorf("verbose=%t: MCP logging enabled=%t", verbose, enabled)
		}
	}
}
