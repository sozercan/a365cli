package commands

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"bytes"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"github.com/sozercan/a365cli/internal/auth"
	"github.com/sozercan/a365cli/internal/config"
	"github.com/sozercan/a365cli/internal/mcp"
	"github.com/sozercan/a365cli/internal/output"
)

// signedIn gives the test a home of its own with a saved login, and keeps
// tokens in memory only.
func signedIn(t *testing.T, record any) (*Context, *bytes.Buffer) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("A365_DISABLE_PERSISTENT_TOKEN_CACHE", "1")
	t.Setenv("A365_WORKIQ_CLIENT_ID", "")
	if record != nil {
		if err := config.WriteFile(config.AuthRecordFile, record); err != nil {
			t.Fatal(err)
		}
	}
	out := &bytes.Buffer{}
	return &Context{Ctx: t.Context(), NoInput: true, Tokens: map[config.SignIn]mcp.TokenProvider{}, Output: &output.Formatter{Writer: out}}, out
}

var alice = &auth.Login{AuthenticationRecord: azidentity.AuthenticationRecord{Username: "alice@contoso.com", Version: "1.0"}}

func TestAuthStatus(t *testing.T) {
	ctx, out := signedIn(t, alice)
	if err := (&AuthStatusCmd{}).Run(ctx); err != nil || !strings.Contains(out.String(), "Cached account: alice@contoso.com (token not verified)") {
		t.Errorf("signed in: %q, %v", out, err)
	}
	ctx, out = signedIn(t, nil)
	if err := (&AuthStatusCmd{}).Run(ctx); err != nil || !strings.Contains(out.String(), "Not authenticated") {
		t.Errorf("not signed in: %q, %v", out, err)
	}
	ctx, _ = signedIn(t, "not a record")
	if err := (&AuthStatusCmd{}).Run(ctx); err == nil || !strings.Contains(err.Error(), "a365 auth logout") {
		t.Errorf("corrupt record: err = %v, want a way out", err)
	}
}

// Logout must not claim to have removed tokens that this build cannot reach.
func TestAuthLogoutSaysWhenTokensRemain(t *testing.T) {
	ctx, out := signedIn(t, alice)
	if err := (&AuthLogoutCmd{}).Run(ctx); err != nil {
		t.Fatal(err)
	}
	if got := out.String(); !strings.Contains(got, "tokens may remain") || strings.Contains(got, "credentials removed") {
		t.Errorf("logout output = %q", got)
	}
}

func TestAuthToken(t *testing.T) {
	encode := func(v any) string {
		data, err := json.Marshal(v)
		if err != nil {
			t.Fatal(err)
		}
		return base64.RawURLEncoding.EncodeToString(data)
	}
	token := encode(object{"alg": "none"}) + "." + encode(object{"upn": "alice@contoso.com", "scp": "Mail.Read", "exp": 1000000000}) + ".signature"
	for format, want := range map[output.Format]string{
		output.FormatJSON:  `"upn": "alice@contoso.com"`,
		output.FormatHuman: "User:      alice@contoso.com\n",
	} {
		ctx, out := signedIn(t, nil)
		ctx.Output.Format, ctx.Tokens[config.GatewaySignIn] = format, staticToken(token)
		if err := (&AuthTokenCmd{}).Run(ctx); err != nil || !strings.Contains(out.String(), want) {
			t.Errorf("%v, output:\n%s\nwant %s", err, out, want)
		}
		if format == output.FormatHuman && !strings.Contains(out.String(), "(EXPIRED ") {
			t.Errorf("output does not say that the token expired:\n%s", out)
		}
	}
	ctx, _ := signedIn(t, nil)
	ctx.Tokens[config.GatewaySignIn] = staticToken("opaque")
	if err := (&AuthTokenCmd{}).Run(ctx); err == nil {
		t.Error("an opaque token was decoded")
	}
}

// With no sign-in at all, both ask for the regular login; a pinned
// A365_WORKIQ_CLIENT_ID needs the dedicated one.
func TestTokensRequireSignIn(t *testing.T) {
	ctx, _ := signedIn(t, nil)
	for _, signIn := range []config.SignIn{config.GatewaySignIn, config.WorkIQSignIn} {
		if _, err := ctx.tokens(signIn); !errors.Is(err, auth.ErrNotSignedIn) {
			t.Errorf("sign-in %d: err = %v, want ErrNotSignedIn", signIn, err)
		}
	}
	t.Setenv("A365_WORKIQ_CLIENT_ID", "00000000-0000-0000-0000-000000000000")
	if _, err := ctx.tokens(config.WorkIQSignIn); err == nil || !strings.Contains(err.Error(), "auth login --workiq") {
		t.Errorf("err = %v, want a hint to run 'a365 auth login --workiq'", err)
	}
}

func TestTokensHeadlessWithoutPersistentCache(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("browser launcher detection only applies on linux")
	}
	bin := t.TempDir()
	t.Setenv("PATH", bin)
	ctx, _ := signedIn(t, alice)
	if _, err := ctx.tokens(config.GatewaySignIn); !errors.Is(err, auth.ErrHeadlessWithoutPersistentCache) {
		t.Errorf("err = %v, want ErrHeadlessWithoutPersistentCache", err)
	}
	// With a browser launcher available, the interactive fallback stays usable.
	if err := os.WriteFile(filepath.Join(bin, "xdg-open"), []byte("#!/bin/sh\n"), 0o700); err != nil { //nolint:gosec // test launcher stub
		t.Fatal(err)
	}
	if tokens, err := ctx.tokens(config.GatewaySignIn); err != nil || tokens == nil {
		t.Errorf("with a browser launcher: %v", err)
	}
}

// Work IQ has its own Entra resource, so its requests must carry the Work IQ
// token while gateway requests keep the agent365 token.
func TestEachServiceGetsItsOwnToken(t *testing.T) {
	ctx, _ := mockServer(t, func(request) any { return text("{}") })
	used := map[string]config.SignIn{}
	for _, service := range []config.Service{config.WorkIQ, service("mail")} {
		for signIn := range ctx.Tokens {
			ctx.Tokens[signIn] = func(context.Context) (string, error) {
				used[service.Name] = signIn
				return "token", nil
			}
		}
		tool := map[string]string{"workiq": "ask", "mail": "GetMessage"}[service.Name]
		if _, err := ctx.Do(Operation{Service: service, Tool: tool}); err != nil {
			t.Fatal(err)
		}
	}
	if used["workiq"] != config.WorkIQSignIn || used["mail"] != config.GatewaySignIn || len(used) != 2 {
		t.Errorf("tokens used = %v, want each service's own", used)
	}
}

// The regular sign-in is tried first; when it fails the dedicated Work IQ
// sign-in is used, and later calls go straight to the source that worked.
func TestTokenChainFallsBackAndSticks(t *testing.T) {
	calls := 0
	refused := tokenSource{"primary", func(context.Context) (string, error) { calls++; return "", errors.New("consent required") }}
	chain := chainTokens([]tokenSource{refused, {"workiq", staticToken("workiq-token")}})
	for range 2 {
		if token, err := chain(t.Context()); err != nil || token != "workiq-token" {
			t.Fatalf("token = %q, %v", token, err)
		}
	}
	if calls != 1 {
		t.Errorf("primary tried %d times, want 1 (stick with the working source)", calls)
	}
	if _, err := chainTokens([]tokenSource{refused})(t.Context()); err == nil || !strings.Contains(err.Error(), config.WorkIQScope) || !strings.Contains(err.Error(), "auth login --workiq") {
		t.Errorf("err = %v, want the scope and the --workiq fallback hint", err)
	}
}
