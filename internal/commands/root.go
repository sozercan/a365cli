package commands

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/sozercan/a365cli/internal/auth"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// Context is the shared context passed to all command handlers.
type Context struct {
	Ctx           context.Context
	TokenProvider mcp.TokenProvider
	// WorkIQTokenProvider supplies tokens for the Work IQ endpoint, which has
	// its own client and consent. It is built on first use when nil.
	WorkIQTokenProvider mcp.TokenProvider
	Output              *output.Formatter
	Verbose             bool
	ClientID            string
	TenantID            string
	UserUPN             string // Signed-in user's UPN (email), from cached auth record

	// Safety flags
	Force   bool // Skip confirmation prompts
	NoInput bool // Never prompt; fail instead (CI mode)
	DryRun  bool // Preview write operations without executing
}

// NewMCPClient creates an MCP client for the given endpoint, wired with auth and verbose settings.
func (c *Context) NewMCPClient(endpoint string) *mcp.Client {
	provider := c.TokenProvider
	if config.IsWorkIQEndpoint(endpoint) {
		provider = c.workIQTokens
	}
	client := mcp.NewClient(endpoint, provider)
	if c.Verbose {
		client.SetVerbose(func(format string, args ...any) {
			fmt.Fprintf(os.Stderr, format+"\n", args...)
		})
	}
	return client
}

// CallToolData initializes the MCP server, invokes one tool, and extracts the
// domain data from the MCP response. It centralizes the standard command
// execution path so handlers only describe the tool name, arguments, and
// rendering behavior.
func (c *Context) CallToolData(endpoint, toolName, action string, args map[string]any) (map[string]any, error) {
	client := c.NewMCPClient(endpoint)
	if err := client.Initialize(c.Ctx); err != nil {
		return nil, fmt.Errorf("initialize: %w", err)
	}

	if action == "" {
		action = toolName
	}

	resp, err := client.CallTool(c.Ctx, toolName, args)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", action, err)
	}

	// Servers report tool execution failures inside a successful JSON-RPC
	// result (isError or an "Error executing tool: ..." text payload). Surface
	// them as errors so the command exits non-zero instead of printing them.
	if toolErr := mcp.ToolCallError(toolName, resp); toolErr != nil {
		return nil, fmt.Errorf("%s: %w", action, toolErr)
	}

	return output.ExtractContent(resp)
}

// EnsureAuth checks that the user is authenticated and sets up the token provider.
// If no cached auth record exists (e.g., after logout), it performs a full
// interactive login to re-establish credentials.
func (c *Context) EnsureAuth() error {
	if c.TokenProvider != nil {
		return nil
	}

	if !auth.HasCachedAuth() {
		return fmt.Errorf("authentication required — run 'a365 auth login' first")
	}

	cred, err := auth.NewCredentialWithOptions(c.ClientID, c.TenantID, auth.CredentialOptions{
		DisableAutomaticAuthentication:           true,
		AllowAutomaticAuthenticationWithoutCache: c.CanPrompt() && !c.NoInput,
	})
	if err != nil {
		return fmt.Errorf("authentication required — run 'a365 auth login' first: %w", err)
	}

	// Without a durable cache, every process must sign in interactively; with
	// no browser launcher that can only fail with an obscure exec error.
	if !cred.PersistentCache() && !auth.BrowserAvailable() {
		return auth.ErrHeadlessWithoutPersistentCache
	}

	c.TokenProvider = cred.TokenProvider()
	c.UserUPN = auth.GetCachedUsername()
	return nil
}

// workIQTokens returns a Work IQ token, choosing its source on first use.
func (c *Context) workIQTokens(ctx context.Context) (string, error) {
	if c.WorkIQTokenProvider == nil {
		provider, err := c.newWorkIQTokenProvider()
		if err != nil {
			return "", err
		}
		c.WorkIQTokenProvider = provider
	}
	return c.WorkIQTokenProvider(ctx)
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
	base := auth.CredentialOptions{
		DisableAutomaticAuthentication:           true,
		AllowAutomaticAuthenticationWithoutCache: c.CanPrompt() && !c.NoInput,
	}
	var sources []workIQSource
	add := func(clientID string, opts auth.CredentialOptions) {
		cred, err := auth.NewCredentialWithOptions(clientID, c.TenantID, opts)
		if err != nil {
			sources = append(sources, workIQSource{clientID, func(context.Context) (string, error) { return "", err }})
			return
		}
		sources = append(sources, workIQSource{clientID, cred.TokenProvider()})
	}

	hasDedicated := auth.HasCachedAuthFile(config.WorkIQAuthRecordFile)
	if pinned := config.WorkIQClientIDOverride(); pinned != "" {
		if !hasDedicated {
			return nil, fmt.Errorf("A365_WORKIQ_CLIENT_ID is set: sign in with 'a365 auth login --workiq'")
		}
		add(pinned, auth.WorkIQOptions(base))
	} else {
		if auth.HasCachedAuth() {
			clientID := c.ClientID
			if clientID == "" {
				clientID = config.DefaultClientID
			}
			opts := base
			opts.Scope = config.WorkIQScope
			add(clientID, opts)
		}
		if hasDedicated {
			add(config.DefaultWorkIQClientID, auth.WorkIQOptions(base))
		}
		if len(sources) == 0 {
			return nil, fmt.Errorf("authentication required — run 'a365 auth login' first")
		}
	}
	return chainWorkIQSources(sources), nil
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

// ValidateDryRun connects to the MCP server, fetches tool schemas (cached),
// validates the given args against the tool's published schema, and prints
// the dry-run output with validation results.
// displayData is shown in the dry-run output; mcpArgs are validated against
// the schema and should be the exact map used for execution.
// If the server is unreachable or schemas cannot be fetched, the dry-run
// output degrades gracefully with a "validation skipped" warning.
func (c *Context) ValidateDryRun(endpoint, toolName, action string, displayData, mcpArgs map[string]any) error {
	var vr *mcp.ValidationResult

	client := c.NewMCPClient(endpoint)
	if err := client.Initialize(c.Ctx); err == nil {
		if tools, err := client.ListToolsCached(c.Ctx); err == nil {
			vr = validateDryRunArgs(tools, toolName, mcpArgs)
		}
	}

	return c.Output.PrintDryRunValidated(action, displayData, vr)
}

// Compile only the requested tool's schema. An empty registry still reports
// an unknown tool, while an unparseable selected schema skips validation.
func validateDryRunArgs(tools []mcp.ToolInfo, toolName string, args map[string]any) *mcp.ValidationResult {
	var selected []mcp.ToolInfo
	for _, tool := range tools {
		if tool.Name == toolName {
			selected = append(selected, tool)
		}
	}
	reg, err := mcp.NewSchemaRegistry(selected)
	if err != nil {
		return nil
	}
	result := reg.Validate(toolName, args)
	return &result
}
