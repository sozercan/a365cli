// Package auth signs in to Entra ID and keeps what later commands need of it.
package auth

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"slices"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
	"github.com/Azure/azure-sdk-for-go/sdk/azcore/policy"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"github.com/sozercan/a365cli/internal/config"
)

// interactiveCredential is the subset of azidentity user credentials used here.
// Both InteractiveBrowserCredential and DeviceCodeCredential satisfy it.
type interactiveCredential interface {
	GetToken(ctx context.Context, opts policy.TokenRequestOptions) (azcore.AccessToken, error)
	Authenticate(ctx context.Context, opts *policy.TokenRequestOptions) (azidentity.AuthenticationRecord, error)
}

// Credential signs in to a profile.
type Credential struct {
	cred    interactiveCredential
	profile Profile
	// tenant is the tenant setting the credential signs in with.
	tenant     string
	persistent bool
}

// ErrHeadlessWithoutPersistentCache reports that a login can't be reused by
// later processes because there is no durable token cache, and no local
// browser is available to sign in again.
var ErrHeadlessWithoutPersistentCache = errors.New("this a365 build has no persistent token cache, so a login on a machine without a browser can't be reused by later commands — install a CGO-enabled build with 'make install' (see README › Authentication)")

// PersistentCache reports whether tokens acquired by this credential are
// stored in a durable cache that later CLI processes can use silently.
func (c *Credential) PersistentCache() bool { return c.persistent }

// CredentialOptions controls how a credential signs in when asked to. Getting a
// token never does, but for SignInWithoutCache.
type CredentialOptions struct {
	// SignInWithoutCache lets a build that cannot save tokens open a browser
	// whenever one is needed, instead of failing.
	SignInWithoutCache bool
	// DeviceCodePrompt, if set, selects the device code flow instead of
	// opening a browser, and receives its instructions.
	DeviceCodePrompt io.Writer
	// RedirectPort fixes the local port of the browser flow's
	// http://localhost redirect listener (0 picks a random free port).
	RedirectPort int
}

// BrowserAvailable reports whether a browser launcher is likely available.
// On Linux this mirrors the launchers the underlying MSAL library tries.
func BrowserAvailable() bool {
	return runtime.GOOS != "linux" || slices.ContainsFunc(linuxLaunchers, func(name string) bool {
		_, err := exec.LookPath(name)
		return err == nil
	})
}

// NewCredential creates a credential for the profile, selecting the account of
// its saved login if there is one. An empty tenantID signs in to any tenant.
func (p Profile) NewCredential(tenantID string, options CredentialOptions) (*Credential, error) {
	opts, persistent, err := p.browserOptions(tenantID, options)
	if err != nil {
		return nil, err
	}
	var cred interactiveCredential
	if options.DeviceCodePrompt == nil {
		cred, err = azidentity.NewInteractiveBrowserCredential(opts)
	} else {
		cred, err = azidentity.NewDeviceCodeCredential(&azidentity.DeviceCodeCredentialOptions{
			AuthenticationRecord:           opts.AuthenticationRecord,
			Cache:                          opts.Cache,
			ClientID:                       opts.ClientID,
			DisableAutomaticAuthentication: opts.DisableAutomaticAuthentication,
			TenantID:                       opts.TenantID,
			UserPrompt: func(_ context.Context, msg azidentity.DeviceCodeMessage) error {
				_, err := fmt.Fprintln(options.DeviceCodePrompt, msg.Message)
				return err
			},
		})
	}
	if err != nil {
		return nil, fmt.Errorf("create credential: %w", err)
	}
	return &Credential{cred: cred, profile: p, tenant: tenantID, persistent: persistent}, nil
}

// browserOptions returns the options of the browser flow, and whether tokens
// are kept in a cache that survives between CLI invocations.
func (p Profile) browserOptions(tenantID string, options CredentialOptions) (*azidentity.InteractiveBrowserCredentialOptions, bool, error) {
	opts := &azidentity.InteractiveBrowserCredentialOptions{ClientID: p.ClientID, TenantID: tenantID}
	login, err := p.Login()
	switch {
	case err == nil:
		opts.AuthenticationRecord = login.AuthenticationRecord
	case !errors.Is(err, ErrNotSignedIn):
		return nil, false, err
	}
	if options.RedirectPort > 0 {
		opts.RedirectURL = fmt.Sprintf("http://localhost:%d", options.RedirectPort)
	}
	persistent, err := applyTokenCache(&opts.Cache)
	if err != nil {
		if !options.SignInWithoutCache {
			return nil, false, fmt.Errorf("initialize persistent token cache: %w", err)
		}
		fmt.Fprintf(os.Stderr, "Warning: persistent token cache unavailable; using interactive in-memory authentication: %v\n", err)
	}
	opts.DisableAutomaticAuthentication = persistent || !options.SignInWithoutCache
	return opts, persistent, nil
}

func (c *Credential) getToken(ctx context.Context) (azcore.AccessToken, error) {
	return c.cred.GetToken(ctx, policy.TokenRequestOptions{Scopes: []string{c.profile.Scope}})
}

// Token returns a bearer token from the saved login.
func (c *Credential) Token(ctx context.Context) (string, error) {
	token, err := c.getToken(ctx)
	if _, ok := errors.AsType[*azidentity.AuthenticationRequiredError](err); ok {
		return "", fmt.Errorf("authentication required — run '%s' first: %w", c.profile.LoginCommand, err)
	}
	if err != nil {
		return "", fmt.Errorf("get token: %w", err)
	}
	return token.Token, nil
}

// Authenticate performs the interactive login and saves it for later commands.
func (c *Credential) Authenticate(ctx context.Context) (azcore.AccessToken, error) {
	record, err := c.cred.Authenticate(ctx, &policy.TokenRequestOptions{Scopes: []string{c.profile.Scope}})
	if err != nil {
		return azcore.AccessToken{}, fmt.Errorf("authenticate: %w", err)
	}
	cache := ""
	if c.persistent {
		cache = persistentTokenCacheName
	}
	// A successful login must be durable enough for the next command to select
	// the same account. Report persistence failures instead of claiming success.
	login := &Login{record, loginDetails{RequestedTenant: c.tenant, TokenCache: &cache}}
	if err := config.WriteFile(c.profile.RecordFile, login); err != nil {
		return azcore.AccessToken{}, fmt.Errorf("cache auth record: %w", err)
	}
	token, err := c.getToken(ctx)
	if err != nil {
		return azcore.AccessToken{}, fmt.Errorf("get token after auth: %w", err)
	}
	return token, nil
}
