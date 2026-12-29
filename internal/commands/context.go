// Package commands implements the command line: one file per service, over a
// Context that signs in, calls tools, previews, confirms, and prints.
package commands

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"

	"github.com/sozercan/a365cli/internal/auth"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// Context is the shared context passed to all command handlers.
type Context struct {
	Ctx context.Context
	// Gateway addresses the agent365 gateway.
	Gateway config.Gateway
	// Tokens supplies tokens for each sign-in. A provider is built on first
	// use, so a command needs only the sign-ins of the services it calls.
	Tokens   map[config.SignIn]mcp.TokenProvider
	Output   *output.Formatter
	Verbose  bool
	ClientID string
	TenantID string // sign-in tenant: a GUID, a domain, or an alias

	ReadOnly bool // Only permit known reads, including after argument preparation
	Force    bool // Skip confirmation prompts
	NoInput  bool // Never prompt; fail instead (CI mode)
	DryRun   bool // Preview write operations without executing

	mu      sync.Mutex             // guards Tokens and clients
	clients map[string]*mcp.Client // by service name
}

// client returns the MCP client for a service, with the sign-in, endpoint, and
// timeout the service calls for. A command's calls to a service share one, and
// so its connections and session. It sends nothing.
func (c *Context) client(service config.Service) (*mcp.Client, error) {
	tokens, err := c.tokens(service.SignIn)
	if err != nil {
		return nil, err
	}
	endpoint, err := service.Endpoint(c.Gateway)
	if err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if client := c.clients[service.Name]; client != nil {
		return client, nil
	}
	client := mcp.NewClient(endpoint, tokens, service.ResponseHeaderTimeout())
	if c.Verbose {
		client.Log = c.log
	}
	if c.clients == nil {
		c.clients = map[string]*mcp.Client{}
	}
	c.clients[service.Name] = client
	return client, nil
}

// log prints details for debugging.
func (c *Context) log(format string, args ...any) {
	if c.Verbose {
		fmt.Fprintf(os.Stderr, format+"\n", args...)
	}
}

// tokens returns the token provider for a sign-in. It fails if there is no
// saved login.
func (c *Context) tokens(signIn config.SignIn) (mcp.TokenProvider, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if tokens := c.Tokens[signIn]; tokens != nil {
		return tokens, nil
	}
	build := c.gatewayTokens
	if signIn == config.WorkIQSignIn {
		build = c.workIQTokens
	}
	tokens, err := build()
	if err != nil {
		return nil, err
	}
	c.Tokens[signIn] = tokens
	return tokens, nil
}

func (c *Context) gatewayTokens() (mcp.TokenProvider, error) {
	cred, err := c.savedCredential(auth.GatewayProfile(c.ClientID))
	if err != nil {
		return nil, err
	}
	// Without a durable cache, every process must sign in interactively; with
	// no browser launcher that can only fail with an obscure exec error.
	if !cred.PersistentCache() && !auth.BrowserAvailable() {
		return nil, auth.ErrHeadlessWithoutPersistentCache
	}
	return cred.Token, nil
}

// savedCredential is for commands other than login: it uses saved tokens, and
// opens a browser only when this build cannot save any.
func (c *Context) savedCredential(profile auth.Profile) (*auth.Credential, error) {
	if _, err := profile.Login(); err != nil {
		return nil, err
	}
	return profile.NewCredential(c.TenantID, auth.CredentialOptions{SignInWithoutCache: c.CanPrompt()})
}

// tokenSource is one way to obtain a Work IQ token.
type tokenSource struct {
	clientID string
	token    mcp.TokenProvider
}

// workIQTokens builds the Work IQ token chain. The regular sign-in is tried
// first, requesting the Work IQ scope as a separate token (the gateway token is
// never reused). A dedicated 'auth login --workiq' sign-in, Microsoft's Work IQ
// CLI app, is the fallback for tenants that consented only that app. An
// explicit A365_WORKIQ_CLIENT_ID pins the client instead.
func (c *Context) workIQTokens() (mcp.TokenProvider, error) {
	profiles := []auth.Profile{auth.WorkIQProfile()}
	pinned := config.WorkIQClientIDOverride() != ""
	if !pinned {
		regular := auth.GatewayProfile(c.ClientID)
		regular.Scope = config.WorkIQScope
		profiles = []auth.Profile{regular, auth.WorkIQProfile()}
	}
	var sources []tokenSource
	for _, profile := range profiles {
		cred, err := c.savedCredential(profile)
		if errors.Is(err, auth.ErrNotSignedIn) {
			continue
		}
		token := cred.Token
		if err != nil { // reported if no other source works
			token = func(context.Context) (string, error) { return "", err }
		}
		sources = append(sources, tokenSource{profile.ClientID, token})
	}
	switch {
	case len(sources) > 0:
		return chainTokens(sources), nil
	case pinned:
		return nil, errors.New("A365_WORKIQ_CLIENT_ID is set: sign in with 'a365 auth login --workiq'")
	default:
		return nil, auth.ErrNotSignedIn
	}
}

// chainTokens tries each source in order and sticks with the first one that
// succeeds.
func chainTokens(sources []tokenSource) mcp.TokenProvider {
	return func(ctx context.Context) (string, error) {
		var failures []string
		for i, source := range sources {
			token, err := source.token(ctx)
			if err == nil {
				sources = sources[i:] // keep using the source that works
				return token, nil
			}
			failures = append(failures, fmt.Sprintf("client %s: %v", source.clientID, err))
		}
		return "", fmt.Errorf("cannot get a Work IQ token (scope %s): %s; if your tenant has consented only Microsoft's Work IQ CLI app, run 'a365 auth login --workiq', otherwise ask an administrator to grant consent",
			config.WorkIQScope, strings.Join(failures, "; "))
	}
}

// Confirm asks before a destructive action. It returns nil only if the user
// agrees or gave --force, and fails when it cannot ask.
func (c *Context) Confirm(action string) error {
	if c.Force {
		return nil
	}
	if !c.CanPrompt() {
		return fmt.Errorf("refusing to %s without --force (non-interactive)", action)
	}
	fmt.Fprintf(os.Stderr, "Proceed to %s? [y/N]: ", action)
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if answer := strings.ToLower(strings.TrimSpace(line)); err != nil || answer != "y" && answer != "yes" {
		return errors.New("cancelled")
	}
	return nil
}

// CanPrompt reports whether interactive prompting is allowed.
func (c *Context) CanPrompt() bool { return !c.NoInput && isTerminal(os.Stdin) }

// isTerminal reports whether a file is a terminal, not a pipe.
func isTerminal(file *os.File) bool {
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
