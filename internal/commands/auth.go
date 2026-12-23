package commands

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/sozercan/a365cli/internal/auth"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// AuthCmd groups authentication subcommands.
type AuthCmd struct {
	Login  AuthLoginCmd  `cmd:"" help:"Log in via browser or device code (interactive)"`
	Status AuthStatusCmd `cmd:"" help:"Show current authentication status"`
	Token  AuthTokenCmd  `cmd:"" help:"Show current token details (scopes, expiry)"`
	Logout AuthLogoutCmd `cmd:"" help:"Log out and clear cached credentials"`
}

// AuthLoginCmd performs interactive browser or device code login.
type AuthLoginCmd struct {
	NoBrowser  bool `help:"Don't launch a browser; print the sign-in URL to open on another machine. The browser there must reach this host's --port on localhost (e.g. ssh -L). Used automatically when no browser launcher is found." xor:"flow"`
	Port       int  `help:"Local redirect port used with --no-browser (default 8400; 12798 with --workiq)." default:"0"`
	DeviceCode bool `help:"Sign in with a device code instead of a browser redirect. Some tenants block this flow with Conditional Access." xor:"flow"`
	WorkIQ     bool `name:"workiq" help:"Sign in with Microsoft's Work IQ CLI app (or A365_WORKIQ_CLIENT_ID); only needed when your tenant has not consented Work IQ for the regular client."`
}

// loginPort resolves the redirect port: an explicit --port, else the
// profile default (the Work IQ client is registered for port 12798).
func (c *AuthLoginCmd) loginPort() int {
	switch {
	case c.Port != 0:
		return c.Port
	case c.WorkIQ:
		return config.WorkIQRedirectPort
	default:
		return 8400
	}
}

func (c *AuthLoginCmd) Run(ctx *Context) error {
	if ctx.NoInput || !isTerminal() {
		return fmt.Errorf("login requires interactive input")
	}
	port := c.loginPort()
	if port < 1 || port > 65535 {
		return fmt.Errorf("invalid --port %d: must be between 1 and 65535", port)
	}

	noBrowser := c.NoBrowser
	if !noBrowser && !c.DeviceCode && !auth.BrowserAvailable() {
		fmt.Fprintln(ctx.Output.Writer, "No browser launcher found; printing the sign-in URL instead (--no-browser).")
		noBrowser = true
	}
	if !noBrowser && !c.DeviceCode {
		fmt.Fprintln(ctx.Output.Writer, "Opening browser for authentication...")
	}

	profile := auth.GatewayProfile(ctx.ClientID)
	credOpts := auth.CredentialOptions{
		DisableAutomaticAuthentication:           true,
		AllowAutomaticAuthenticationWithoutCache: true,
		DeviceCode:                               c.DeviceCode,
		DeviceCodePrompt:                         ctx.Output.Writer,
	}
	if noBrowser {
		credOpts.RedirectPort = port
	}
	if c.WorkIQ {
		profile = auth.WorkIQProfile()
		credOpts.RedirectPort = port // its client is registered for one port
	}
	cred, err := profile.NewCredential(ctx.TenantID, credOpts)
	if err != nil {
		return fmt.Errorf("create credential: %w", err)
	}
	// A headless login is only useful if later commands can reuse its tokens.
	if (noBrowser || c.DeviceCode) && !cred.PersistentCache() {
		return auth.ErrHeadlessWithoutPersistentCache
	}

	// Cancel cleanly on Ctrl+C so temporary login state is cleaned up.
	sigCtx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	var token azcore.AccessToken
	if noBrowser {
		token, err = cred.AuthenticateWithoutBrowser(sigCtx, func(u string) {
			printNoBrowserInstructions(ctx.Output.Writer, u, port)
		})
	} else {
		token, err = cred.Authenticate(sigCtx)
	}
	if err != nil {
		if !noBrowser && !c.DeviceCode {
			return fmt.Errorf("login failed (on a headless machine, try 'a365 auth login --no-browser'): %w", err)
		}
		return fmt.Errorf("login failed: %w", err)
	}

	username := ""
	if login, err := profile.Login(); err == nil {
		username = login.Username
	}
	if username != "" {
		fmt.Fprintf(ctx.Output.Writer, "Authenticated as %s\n", username)
	} else {
		fmt.Fprintln(ctx.Output.Writer, "Authenticated successfully")
	}
	fmt.Fprintf(ctx.Output.Writer, "Token expires: %s\n", token.ExpiresOn.Local().Format("2006-01-02 15:04:05"))

	return nil
}

// AuthStatusCmd shows current auth status.
type AuthStatusCmd struct{}

func (c *AuthStatusCmd) Run(ctx *Context) error {
	regular := auth.GatewayProfile(ctx.ClientID)
	login, err := regular.Login()
	if errors.Is(err, auth.ErrNotSignedIn) {
		fmt.Fprintf(ctx.Output.Writer, "Not authenticated. Run '%s' to sign in.\n", regular.LoginCommand)
	} else if err != nil {
		return err
	} else {
		printLoginStatus(ctx, regular, login)
	}

	// The dedicated Work IQ sign-in is optional, so its absence is not news.
	workIQ := auth.WorkIQProfile()
	login, err = workIQ.Login()
	if errors.Is(err, auth.ErrNotSignedIn) {
		return nil
	}
	if err != nil {
		return err
	}
	printLoginStatus(ctx, workIQ, login)
	return nil
}

// printLoginStatus describes a saved login. Its tokens are kept elsewhere and
// are not checked here.
func printLoginStatus(ctx *Context, profile auth.Profile, login *auth.Login) {
	if login.Username != "" {
		fmt.Fprintf(ctx.Output.Writer, "%sCached account: %s (token not verified)\n", profile.Label, login.Username)
	} else {
		fmt.Fprintf(ctx.Output.Writer, "%sCached account record found (token not verified)\n", profile.Label)
	}
	if login.SavedElsewhere() {
		fmt.Fprintf(ctx.Output.Writer, "%sTokens were saved by another a365 build (cache %q); run '%s' to use this one.\n", profile.Label, *login.TokenCache, profile.LoginCommand)
	}
}

// AuthLogoutCmd clears cached credentials.
type AuthLogoutCmd struct{}

func (c *AuthLogoutCmd) Run(ctx *Context) error {
	left, err := auth.Logout()
	mcp.ClearSessions()
	if errors.Is(err, auth.ErrNotSignedIn) {
		fmt.Fprintln(ctx.Output.Writer, "Not signed in; there is no saved login to remove.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("logout: %w", err)
	}
	if len(left) == 0 {
		fmt.Fprintln(ctx.Output.Writer, "Logged out successfully. Cached credentials removed.")
		return nil
	}
	fmt.Fprintln(ctx.Output.Writer, "Logged out, but this a365 build cannot clear the OS token cache, so tokens may remain there.")
	fmt.Fprintf(ctx.Output.Writer, "Run 'a365 auth logout' with the build that signed in to remove them (cache: %s).\n", strings.Join(left, ", "))
	return nil
}

// AuthTokenCmd shows decoded token details.
type AuthTokenCmd struct{}

func (c *AuthTokenCmd) Run(ctx *Context) error {
	if err := ctx.EnsureAuth(); err != nil {
		return err
	}

	token, err := ctx.TokenProvider(context.Background())
	if err != nil {
		return fmt.Errorf("get token: %w", err)
	}

	// Decode JWT payload (part 2 of 3)
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return fmt.Errorf("invalid token format (expected JWT)")
	}

	// Add padding if needed
	payload := parts[1]
	switch len(payload) % 4 {
	case 2:
		payload += "=="
	case 3:
		payload += "="
	}

	decoded, err := base64.URLEncoding.DecodeString(payload)
	if err != nil {
		return fmt.Errorf("decode token: %w", err)
	}

	var claims map[string]any
	if err := json.Unmarshal(decoded, &claims); err != nil {
		return fmt.Errorf("parse token claims: %w", err)
	}

	if ctx.Output.Format == output.FormatJSON {
		return ctx.Output.PrintItem(claims)
	}

	printTokenClaims(ctx.Output.Writer, claims)
	return nil
}

func printNoBrowserInstructions(w io.Writer, signInURL string, port int) {
	fmt.Fprintf(w, `
After sign-in, your browser is redirected to http://localhost:%[1]d.
If your browser runs on a different machine, forward that port to this host first, e.g.:

    ssh -L %[1]d:localhost:%[1]d <this-host>

(VS Code Remote and similar tools may forward it automatically.)

Open this URL in your browser:

    %[2]s

Waiting for sign-in... (Ctrl+C to cancel)
`, port, signInURL)
}

func printTokenClaims(w io.Writer, claims map[string]any) {
	fmt.Fprintf(w, "App ID:    %v\n", claims["appid"])
	fmt.Fprintf(w, "Tenant:    %v\n", claims["tid"])
	fmt.Fprintf(w, "User:      %v\n", claims["upn"])
	fmt.Fprintf(w, "Name:      %v\n", claims["name"])
	fmt.Fprintf(w, "Audience:  %v\n", claims["aud"])

	if scp, ok := claims["scp"]; ok {
		fmt.Fprintf(w, "Scopes:    %v\n", scp)
	} else {
		fmt.Fprintln(w, "Scopes:    (none - check app registration)")
	}

	if exp, ok := claims["exp"].(float64); ok {
		expTime := time.Unix(int64(exp), 0)
		remaining := time.Until(expTime)
		if remaining > 0 {
			fmt.Fprintf(w, "Expires:   %s (in %s)\n", expTime.Local().Format("2006-01-02 15:04:05"), remaining.Round(time.Second))
		} else {
			fmt.Fprintf(w, "Expires:   %s (EXPIRED %s ago)\n", expTime.Local().Format("2006-01-02 15:04:05"), (-remaining).Round(time.Second))
		}
	}
}
