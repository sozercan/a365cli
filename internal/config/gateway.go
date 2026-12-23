package config

import (
	"errors"
	"net/url"
	"strings"

	"github.com/google/uuid"
)

// ErrNoDirectory reports that the gateway's tenant-scoped endpoints cannot be
// addressed because the signed-in directory is not known.
var ErrNoDirectory = errors.New("a concrete Directory tenant ID is required for Agent 365 endpoints; set A365_TENANT_ID to the tenant GUID, or sign in again with 'a365 auth login'")

// Gateway addresses the agent365 MCP gateway.
type Gateway struct {
	// ServersURL replaces Microsoft's gateway with another collection of
	// servers (A365_ENDPOINT): a private gateway or a local mock.
	ServersURL string
	// DirectoryID is the directory (tenant GUID) requests are routed to. It is
	// not the tenant used to sign in, which may be a domain or an alias such
	// as "organizations"; see ResolveDirectoryID.
	DirectoryID string
}

// ServerURL returns the MCP endpoint of a server on the gateway.
func (g Gateway) ServerURL(server string) (string, error) {
	switch {
	case g.ServersURL != "":
		return strings.TrimSuffix(g.ServersURL, "/") + "/" + server + "/", nil
	case g.DirectoryID == "":
		return "", ErrNoDirectory
	default:
		return gatewayRoot + "tenants/" + url.PathEscape(g.DirectoryID) + "/servers/" + server, nil
	}
}

// DiscoverURL returns the gateway's catalog of servers. The catalog belongs to
// the gateway itself, one level above its collection of servers.
func (g Gateway) DiscoverURL() (string, error) {
	const catalog = "discoverToolServers"
	if g.ServersURL == "" {
		return gatewayRoot + catalog, nil
	}
	root, isServers := strings.CutSuffix(strings.TrimSuffix(g.ServersURL, "/"), "/servers")
	if !isServers && !strings.HasSuffix(root, "/agents") {
		return "", errors.New("discover requires a gateway base URL ending in /servers/ or /agents/")
	}
	return root + "/" + catalog, nil
}

// ResolveDirectoryID chooses the directory to route gateway requests to.
// configured is the tenant setting, which names the sign-in authority: a GUID,
// a verified domain, or an alias such as "organizations". loginTenant and
// loginDirectory describe the saved sign-in: the authority it was asked for
// and the directory it landed in.
//
// A GUID is a directory. An alias stands for whichever directory was signed in
// to. A domain does so only when the saved sign-in used that same domain:
// otherwise the saved directory may belong to another tenant.
func ResolveDirectoryID(configured, loginTenant, loginDirectory string) string {
	configured = strings.TrimSpace(configured)
	if id := directoryID(configured); id != "" {
		return id
	}
	switch strings.ToLower(configured) {
	case "", "common", "organizations", "consumers", strings.ToLower(strings.TrimSpace(loginTenant)):
		return directoryID(loginDirectory)
	default:
		return ""
	}
}

// directoryID returns s in canonical form if it is a GUID, else "".
func directoryID(s string) string {
	id, err := uuid.Parse(strings.TrimSpace(s))
	if err != nil {
		return ""
	}
	return id.String()
}
