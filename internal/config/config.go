// Package config says where services are, how to reach them, and what the user
// has chosen as defaults.
package config

import (
	"cmp"
	"errors"
	"fmt"
	"net"
	"net/url"
	"os"
	"strings"
)

const (
	// gatewayRoot is Microsoft's agent365 MCP gateway.
	gatewayRoot = "https://agent365.svc.cloud.microsoft/agents/"
	// DefaultAudience is the Entra ID audience for agent365.
	DefaultAudience = "ea9ffc3e-8a23-4a7d-836d-234d7c7565c1"
	// DefaultScope requests all granted scopes.
	DefaultScope = DefaultAudience + "/.default"
	// DefaultClientID is the default Entra app client ID (VS Code MCP extension).
	DefaultClientID = "aebc6443-996d-45c2-90f0-388ff96faa56"
	// AuthRecordFile holds the gateway sign-in.
	AuthRecordFile = "auth-record.json"

	// workIQEndpoint is the Work IQ MCP endpoint.
	workIQEndpoint = "https://workiq.svc.cloud.microsoft/mcp"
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
func WorkIQClientID() string { return cmp.Or(WorkIQClientIDOverride(), DefaultWorkIQClientID) }

// WorkIQClientIDOverride returns A365_WORKIQ_CLIENT_ID, which pins Work IQ to
// that client's dedicated sign-in instead of trying the regular one first.
func WorkIQClientIDOverride() string { return trimmedEnv("A365_WORKIQ_CLIENT_ID") }

func trimmedEnv(name string) string { return strings.TrimSpace(os.Getenv(name)) }

// ValidateEndpointURL rejects malformed endpoints and non-loopback plaintext HTTP.
func ValidateEndpointURL(raw string) error {
	if raw == "" {
		return nil
	}
	u, err := url.Parse(raw)
	switch {
	case err != nil:
		return fmt.Errorf("parse endpoint URL: %w", err)
	case u.Scheme == "" || u.Host == "":
		return errors.New("endpoint must be an absolute URL")
	case u.Scheme == "https":
		return nil
	case u.Scheme != "http":
		return errors.New("endpoint must use https or loopback http")
	case !isLoopbackHost(u.Hostname()):
		return errors.New("non-loopback endpoints must use https")
	}
	return nil
}

func isLoopbackHost(host string) bool {
	return host == "localhost" || strings.HasSuffix(host, ".localhost") || net.ParseIP(host).IsLoopback()
}
