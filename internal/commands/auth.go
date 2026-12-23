package commands

import (
	"cmp"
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
	NoBrowser  bool   `help:"Don't launch a browser; print the sign-in URL to open on another machine. The browser there must reach this host's --port on localhost (e.g. ssh -L). Used automatically when no browser launcher is found." xor:"flow"`
	Port       uint16 `help:"Local redirect port used with --no-browser (default 8400; 12798 with --workiq)." default:"0"`
	DeviceCode bool   `help:"Sign in with a device code instead of a browser redirect. Some tenants block this flow with Conditional Access." xor:"flow"`
	WorkIQ     bool   `name:"workiq" help:"Sign in with Microsoft's Work IQ CLI app (or A365_WORKIQ_CLIENT_ID); only needed when your tenant has not consented Work IQ for the regular client."`
}

// signInFlow is how the user signs in.
type signInFlow int

const (
	launchBrowser signInFlow = iota
	printURL                 // for a browser on another machine
	deviceCode
)

func (c *AuthLoginCmd) flow() signInFlow {
	switch {
	case c.DeviceCode:
		return deviceCode
	case c.NoBrowser || !auth.BrowserAvailable():
		return printURL
	default:
		return launchBrowser
	}
}

func (c *AuthLoginCmd) Run(ctx *Context) error {
	if !ctx.CanPrompt() {
		return errors.New("login requires interactive input")
	}
	w, flow, options := ctx.Output.Writer, c.flow(), auth.CredentialOptions{SignInWithoutCache: true}
	profile, port := auth.GatewayProfile(ctx.ClientID), cmp.Or(int(c.Port), 8400)
	if c.WorkIQ { // its client is registered for one port, in any flow
		profile, port = auth.WorkIQProfile(), cmp.Or(int(c.Port), config.WorkIQRedirectPort)
		options.RedirectPort = port
	}
	switch flow {
	case launchBrowser:
		fmt.Fprintln(w, "Opening browser for authentication...")
	case printURL:
		if !c.NoBrowser {
			fmt.Fprintln(w, "No browser launcher found; printing the sign-in URL instead (--no-browser).")
		}
		options.RedirectPort = port
	case deviceCode:
		options.DeviceCodePrompt = w
	}
	cred, err := profile.NewCredential(ctx.TenantID, options)
	if err != nil {
		return fmt.Errorf("create credential: %w", err)
	}
	// A headless login is only useful if later commands can reuse its tokens.
	if flow != launchBrowser && !cred.PersistentCache() {
		return auth.ErrHeadlessWithoutPersistentCache
	}
	token, err := authenticate(cred, flow, func(url string) { printNoBrowserInstructions(w, url, port) })
	if err != nil {
		return err
	}
	login, err := profile.Login()
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "Authenticated as %s\nToken expires: %s\n", cmp.Or(login.Username, "(unknown account)"), token.ExpiresOn.Local().Format(time.DateTime))
	return nil
}

func authenticate(cred *auth.Credential, flow signInFlow, showURL func(string)) (azcore.AccessToken, error) {
	// Cancel cleanly on Ctrl+C so temporary login state is cleaned up.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	signIn, hint := cred.Authenticate, ""
	switch flow {
	case launchBrowser:
		hint = " (on a headless machine, try 'a365 auth login --no-browser')"
	case printURL:
		signIn = func(ctx context.Context) (azcore.AccessToken, error) {
			return cred.AuthenticateWithoutBrowser(ctx, showURL)
		}
	case deviceCode:
	}
	token, err := signIn(ctx)
	if err != nil {
		return token, fmt.Errorf("login failed%s: %w", hint, err)
	}
	return token, nil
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

// AuthStatusCmd shows current auth status.
type AuthStatusCmd struct{}

func (c *AuthStatusCmd) Run(ctx *Context) error {
	regular := auth.GatewayProfile(ctx.ClientID)
	if err := printLoginStatus(ctx, regular); errors.Is(err, auth.ErrNotSignedIn) {
		fmt.Fprintf(ctx.Output.Writer, "Not authenticated. Run '%s' to sign in.\n", regular.LoginCommand)
	} else if err != nil {
		return err
	}
	// The dedicated Work IQ sign-in is optional, so its absence is not news.
	if err := printLoginStatus(ctx, auth.WorkIQProfile()); !errors.Is(err, auth.ErrNotSignedIn) {
		return err
	}
	return nil
}

// printLoginStatus describes a saved login. Its tokens are kept elsewhere and
// are not checked here.
func printLoginStatus(ctx *Context, profile auth.Profile) error {
	login, err := profile.Login()
	if err != nil {
		return err
	}
	fmt.Fprintf(ctx.Output.Writer, "%sCached account: %s (token not verified)\n", profile.Label, cmp.Or(login.Username, "(unknown)"))
	if login.SavedElsewhere() {
		fmt.Fprintf(ctx.Output.Writer, "%sTokens were saved by another a365 build (cache %q); run '%s' to use this one.\n", profile.Label, *login.TokenCache, profile.LoginCommand)
	}
	return nil
}

// AuthLogoutCmd clears cached credentials.
type AuthLogoutCmd struct{}

func (c *AuthLogoutCmd) Run(ctx *Context) error {
	left, err := auth.Logout()
	mcp.ClearSessions()
	switch {
	case errors.Is(err, auth.ErrNotSignedIn):
		fmt.Fprintln(ctx.Output.Writer, "Not signed in; there is no saved login to remove.")
	case err != nil:
		return fmt.Errorf("logout: %w", err)
	case len(left) == 0:
		fmt.Fprintln(ctx.Output.Writer, "Logged out successfully. Cached credentials removed.")
	default:
		fmt.Fprintln(ctx.Output.Writer, "Logged out, but this a365 build cannot clear the OS token cache, so tokens may remain there.")
		fmt.Fprintf(ctx.Output.Writer, "Run 'a365 auth logout' with the build that signed in to remove them (cache: %s).\n", strings.Join(left, ", "))
	}
	return nil
}

// AuthTokenCmd shows decoded token details.
type AuthTokenCmd struct{}

func (c *AuthTokenCmd) Run(ctx *Context) error {
	tokens, err := ctx.tokens(config.GatewaySignIn)
	if err != nil {
		return err
	}
	token, err := tokens(ctx.Ctx)
	if err != nil {
		return fmt.Errorf("get token: %w", err)
	}
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return errors.New("invalid token format (expected JWT)")
	}
	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return fmt.Errorf("decode token: %w", err)
	}
	var claims object
	if err := json.Unmarshal(payload, &claims); err != nil {
		return fmt.Errorf("parse token claims: %w", err)
	}
	if ctx.Output.Format == output.FormatJSON {
		return ctx.Output.PrintItem(claims)
	}
	printTokenClaims(ctx.Output.Writer, claims)
	return nil
}

func printTokenClaims(w io.Writer, claims object) {
	if claims["scp"] == nil {
		claims["scp"] = "(none - check app registration)"
	}
	for _, line := range []struct{ label, claim string }{
		{"App ID:", "appid"}, {"Tenant:", "tid"}, {"User:", "upn"}, {"Name:", "name"}, {"Audience:", "aud"}, {"Scopes:", "scp"},
	} {
		fmt.Fprintf(w, "%-10s %v\n", line.label, claims[line.claim])
	}
	if exp, ok := claims["exp"].(float64); ok {
		expires := time.Unix(int64(exp), 0)
		remaining := time.Until(expires).Round(time.Second)
		note := fmt.Sprintf("in %s", remaining)
		if remaining <= 0 {
			note = fmt.Sprintf("EXPIRED %s ago", -remaining)
		}
		fmt.Fprintf(w, "%-10s %s (%s)\n", "Expires:", expires.Local().Format(time.DateTime), note)
	}
}
