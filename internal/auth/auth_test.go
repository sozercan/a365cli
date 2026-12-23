package auth

import (
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/sozercan/a365cli/internal/config"
)

// Only a build that cannot save tokens, and may ask, signs in on its own.
func TestAutomaticSignIn(t *testing.T) {
	tempHome(t)
	for _, tt := range []struct{ withoutCache, disabled bool }{{false, true}, {true, false}} {
		t.Setenv(disablePersistentTokenCacheEnv, "1")
		opts, persistent, err := GatewayProfile("").browserOptions("contoso.com", CredentialOptions{SignInWithoutCache: tt.withoutCache, RedirectPort: 8400})
		if err != nil || persistent || opts.DisableAutomaticAuthentication != tt.disabled {
			t.Errorf("%+v: disabled = %v, persistent = %v, %v", tt, opts.DisableAutomaticAuthentication, persistent, err)
		}
		if opts.TenantID != "contoso.com" || opts.RedirectURL != "http://localhost:8400" {
			t.Errorf("options = %+v", opts)
		}
	}
}

func TestNewCredentialForEachFlow(t *testing.T) {
	tempHome(t)
	t.Setenv(disablePersistentTokenCacheEnv, "1")
	for _, options := range []CredentialOptions{{}, {DeviceCodePrompt: io.Discard}} {
		if cred, err := WorkIQProfile().NewCredential("contoso.com", options); err != nil || cred.PersistentCache() {
			t.Errorf("%+v: %+v, %v", options, cred, err)
		}
	}
}

func TestNewCredentialRejectsCorruptAuthRecord(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)

	dir := filepath.Join(home, ".a365")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatalf("create auth dir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dir, "auth-record.json"), []byte("not-json"), 0o600); err != nil {
		t.Fatalf("write auth record: %v", err)
	}

	_, err := GatewayProfile("00000000-0000-0000-0000-000000000000").NewCredential("", CredentialOptions{})
	if err == nil {
		t.Fatal("expected corrupt auth record error")
	}
	if !strings.Contains(err.Error(), "a365 auth logout") {
		t.Fatalf("error = %q, want a way out", err)
	}
}

func TestSaveLoginReturnsPersistenceError(t *testing.T) {
	homeFile := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(homeFile, []byte("file"), 0o600); err != nil {
		t.Fatalf("write home sentinel: %v", err)
	}
	t.Setenv("HOME", homeFile)
	t.Setenv("USERPROFILE", homeFile)

	if err := config.WriteFile(config.AuthRecordFile, &Login{}); err == nil {
		t.Fatal("expected auth-record persistence error")
	}
}

func TestBrowserAvailableWithoutLaunchers(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("launcher detection only applies on linux")
	}
	t.Setenv("PATH", t.TempDir())
	if BrowserAvailable() {
		t.Fatal("BrowserAvailable() = true with no launchers on PATH")
	}
}
