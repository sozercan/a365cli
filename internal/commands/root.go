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
	// TokenProvider supplies gateway tokens. It is built on first use when nil,
	// so commands that need no gateway token need no sign-in.
	TokenProvider mcp.TokenProvider
	// WorkIQTokenProvider supplies tokens for the Work IQ endpoint, which has
	// its own client and consent. It is built on first use when nil.
	WorkIQTokenProvider mcp.TokenProvider
	Output              *output.Formatter
	Verbose             bool
	ClientID            string
	TenantID            string // sign-in tenant: a GUID, a domain, or an alias

	// Safety flags
	Force   bool // Skip confirmation prompts
	NoInput bool // Never prompt; fail instead (CI mode)
	DryRun  bool // Preview write operations without executing

	signIn sync.Mutex // guards building the token providers

	clientsMu sync.Mutex
	clients   map[string]*mcp.Client // by service name
}

// Connect opens an MCP session with a service.
func (c *Context) Connect(service config.Service) (*mcp.Client, error) {
	client, err := c.client(service)
	if err != nil {
		return nil, err
	}
	if err := client.Initialize(c.Ctx); err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}
	return client, nil
}

// client returns the MCP client for a service, with the sign-in, endpoint, and
// timeout the service calls for. A command's calls to a service share one, and
// so its connections and session. It sends nothing.
func (c *Context) client(service config.Service) (*mcp.Client, error) {
	tokens, err := c.tokens(service)
	if err != nil {
		return nil, err
	}
	endpoint, err := service.Endpoint(c.Gateway)
	if err != nil {
		return nil, err
	}
	c.clientsMu.Lock()
	defer c.clientsMu.Unlock()
	if client, ok := c.clients[service.Name]; ok {
		return client, nil
	}
	client := mcp.NewClient(endpoint, tokens, service.ResponseHeaderTimeout())
	if c.Verbose {
		client.SetVerbose(func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, format+"\n", args...)
		})
	}
	if c.clients == nil {
		c.clients = map[string]*mcp.Client{}
	}
	c.clients[service.Name] = client
	return client, nil
}

// tokens returns the token provider for a service's sign-in.
func (c *Context) tokens(service config.Service) (mcp.TokenProvider, error) {
	if service.SignIn == config.WorkIQSignIn {
		c.signIn.Lock()
		defer c.signIn.Unlock()
		if c.WorkIQTokenProvider == nil {
			provider, err := c.newWorkIQTokenProvider()
			if err != nil {
				return nil, err
			}
			c.WorkIQTokenProvider = provider
		}
		return c.WorkIQTokenProvider, nil
	}
	if err := c.EnsureAuth(); err != nil {
		return nil, err
	}
	return c.TokenProvider, nil
}

// EnsureAuth sets up the gateway token provider from the saved login. It fails
// when there is none; signing in is always an explicit 'a365 auth login'.
func (c *Context) EnsureAuth() error {
	c.signIn.Lock()
	defer c.signIn.Unlock()
	if c.TokenProvider != nil {
		return nil
	}

	profile := auth.GatewayProfile(c.ClientID)
	if _, err := profile.Login(); errors.Is(err, auth.ErrNotSignedIn) {
		return errSignInRequired
	} else if err != nil {
		return err
	}

	cred, err := profile.NewCredential(c.TenantID, c.silentCredentialOptions())
	if err != nil {
		return fmt.Errorf("%w: %w", errSignInRequired, err)
	}

	// Without a durable cache, every process must sign in interactively; with
	// no browser launcher that can only fail with an obscure exec error.
	if !cred.PersistentCache() && !auth.BrowserAvailable() {
		return auth.ErrHeadlessWithoutPersistentCache
	}

	c.TokenProvider = cred.TokenProvider()
	return nil
}

var errSignInRequired = errors.New("authentication required — run 'a365 auth login' first")

// silentCredentialOptions are for commands other than login: they use saved
// tokens, and open a browser only when this build cannot save any.
func (c *Context) silentCredentialOptions() auth.CredentialOptions {
	return auth.CredentialOptions{
		DisableAutomaticAuthentication:           true,
		AllowAutomaticAuthenticationWithoutCache: c.CanPrompt(),
	}
}

// workIQSource is one way to obtain a Work IQ token.
type workIQSource struct {
	clientID string
	tokens   mcp.TokenProvider
}

// newWorkIQTokenProvider builds the Work IQ token chain. The regular sign-in
// is tried first, requesting the Work IQ scope as a separate token (the
// gateway token is never reused). A dedicated 'auth login --workiq' sign-in,
// Microsoft's Work IQ CLI app, is the fallback for tenants that consented only
// that app. An explicit A365_WORKIQ_CLIENT_ID pins the client instead.
func (c *Context) newWorkIQTokenProvider() (mcp.TokenProvider, error) {
	var sources []workIQSource
	// add uses a profile if it has a saved login. A login that cannot be used
	// is still a source, so that its error is reported if no other one works.
	add := func(profile auth.Profile) {
		if _, err := profile.Login(); errors.Is(err, auth.ErrNotSignedIn) {
			return
		}
		cred, err := profile.NewCredential(c.TenantID, c.silentCredentialOptions())
		if err != nil {
			sources = append(sources, workIQSource{profile.ClientID, func(context.Context) (string, error) { return "", err }})
			return
		}
		sources = append(sources, workIQSource{profile.ClientID, cred.TokenProvider()})
	}

	if config.WorkIQClientIDOverride() == "" {
		add(auth.GatewayProfile(c.ClientID).WithScope(config.WorkIQScope))
	}
	add(auth.WorkIQProfile())
	switch {
	case len(sources) > 0:
		return chainWorkIQSources(sources), nil
	case config.WorkIQClientIDOverride() != "":
		return nil, errors.New("A365_WORKIQ_CLIENT_ID is set: sign in with 'a365 auth login --workiq'")
	default:
		return nil, errSignInRequired
	}
}

// chainWorkIQSources tries each source in order and sticks with the first one
// that succeeds.
func chainWorkIQSources(sources []workIQSource) mcp.TokenProvider {
	return func(ctx context.Context) (string, error) {
		var failures []string
		for i, source := range sources {
			token, err := source.tokens(ctx)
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

// Confirm prompts the user for confirmation before a destructive action.
// Returns nil if confirmed, error if cancelled.
// Respects --force (skip prompt) and --no-input (hard error).
func (c *Context) Confirm(action string) error {
	if c.Force {
		return nil
	}

	if c.NoInput || !isTerminal() {
		return fmt.Errorf("refusing to %s without --force (non-interactive)", action)
	}

	fmt.Fprintf(os.Stderr, "Proceed to %s? [y/N]: ", action)
	reader := bufio.NewReader(os.Stdin)
	line, err := reader.ReadString('\n')
	if err != nil {
		return fmt.Errorf("cancelled")
	}

	line = strings.TrimSpace(strings.ToLower(line))
	if line == "y" || line == "yes" {
		return nil
	}
	return fmt.Errorf("cancelled")
}

// CanPrompt reports whether interactive prompting is allowed.
func (c *Context) CanPrompt() bool {
	return !c.NoInput && isTerminal()
}

// isTerminal checks if stdin is a terminal (not a pipe).
func isTerminal() bool {
	fi, err := os.Stdin.Stat()
	if err != nil {
		return false
	}
	return fi.Mode()&os.ModeCharDevice != 0
}
