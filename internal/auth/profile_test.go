package auth

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"github.com/sozercan/a365cli/internal/config"
)

const olderRecord = `{
  "authority": "https://login.microsoftonline.com",
  "clientId": "00000000-0000-0000-0000-000000000000",
  "homeAccountId": "home",
  "tenantId": "00000000-0000-0000-0000-000000000001",
  "username": "alice@contoso.com",
  "version": "1.0"
}`

func tempHome(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	return home
}

func saveLogin(t *testing.T, profile Profile, cache *string) {
	t.Helper()
	login := &Login{
		azidentity.AuthenticationRecord{Username: "alice@contoso.com", TenantID: "00000000-0000-0000-0000-000000000001", Version: "1.0"},
		loginDetails{RequestedTenant: "contoso.com", TokenCache: cache},
	}
	if err := config.WriteFile(profile.RecordFile, login); err != nil {
		t.Fatal(err)
	}
}

func TestLoginRoundTrip(t *testing.T) {
	home := tempHome(t)
	profile := GatewayProfile("")
	if _, err := profile.Login(); !errors.Is(err, ErrNotSignedIn) {
		t.Fatalf("err = %v, want ErrNotSignedIn", err)
	}

	saveLogin(t, profile, new("a365"))
	login, err := profile.Login()
	if err != nil {
		t.Fatal(err)
	}
	if login.Username != "alice@contoso.com" || login.RequestedTenant != "contoso.com" || *login.TokenCache != "a365" {
		t.Errorf("login = %+v, want what was saved", login)
	}

	// Older versions of a365 read the same file as a plain azidentity record.
	data, err := os.ReadFile(filepath.Join(home, ".a365", "auth-record.json"))
	if err != nil {
		t.Fatal(err)
	}
	var record azidentity.AuthenticationRecord
	if err := json.Unmarshal(data, &record); err != nil || record.Username != "alice@contoso.com" {
		t.Errorf("record = %+v, %v; want it readable without a365's details", record, err)
	}
}

func TestLoginReadsOlderRecord(t *testing.T) {
	home := tempHome(t)
	if err := os.MkdirAll(filepath.Join(home, ".a365"), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".a365", "auth-record.json"), []byte(olderRecord), 0o600); err != nil {
		t.Fatal(err)
	}
	login, err := GatewayProfile("").Login()
	if err != nil {
		t.Fatal(err)
	}
	if login.Username != "alice@contoso.com" || login.RequestedTenant != "" || login.TokenCache != nil {
		t.Errorf("login = %+v, want the record with its details unknown", login)
	}
}

func TestLoginSavedElsewhere(t *testing.T) {
	t.Setenv(disablePersistentTokenCacheEnv, "1") // this process keeps none
	for name, tt := range map[string]struct {
		cache *string
		want  bool
	}{
		"unknown":       {nil, false},
		"memory only":   {new(""), false},
		"another build": {new("a365-other"), true},
	} {
		if got := (&Login{loginDetails: loginDetails{TokenCache: tt.cache}}).SavedElsewhere(); got != tt.want {
			t.Errorf("%s: SavedElsewhere() = %v, want %v", name, got, tt.want)
		}
	}
}

// A build that cannot clear the OS token cache must say whose tokens it left.
func TestLogoutReportsTokensItCannotClear(t *testing.T) {
	t.Setenv(disablePersistentTokenCacheEnv, "1")
	for name, tt := range map[string]struct {
		cache *string
		want  []string
	}{
		"another build": {new("a365-other"), []string{"a365-other"}},
		"memory only":   {new(""), nil},
		"older a365":    {nil, []string{UnknownTokenCache}},
	} {
		t.Run(name, func(t *testing.T) {
			tempHome(t)
			profile := GatewayProfile("")
			saveLogin(t, profile, tt.cache)
			left, err := Logout()
			if err != nil || !slices.Equal(left, tt.want) {
				t.Errorf("Logout() = %v, %v; want %v", left, err, tt.want)
			}
			if _, err := profile.Login(); !errors.Is(err, ErrNotSignedIn) {
				t.Errorf("after logout: err = %v, want ErrNotSignedIn", err)
			}
		})
	}
}

func TestLogoutWithoutLogin(t *testing.T) {
	t.Setenv(disablePersistentTokenCacheEnv, "1")
	tempHome(t)
	if left, err := Logout(); !errors.Is(err, ErrNotSignedIn) {
		t.Errorf("Logout() = %v, %v; want ErrNotSignedIn", left, err)
	}
}

func TestTokenCacheNames(t *testing.T) {
	names := tokenCacheNames([]string{"a365", "a365-other", UnknownTokenCache})
	for _, want := range []string{"a365", "a365-dev", "a365-other", persistentTokenCacheName} {
		if !slices.Contains(names, want) {
			t.Errorf("names = %v, missing %q", names, want)
		}
	}
	if slices.Contains(names, UnknownTokenCache) {
		t.Errorf("names = %v, want only real caches", names)
	}
	if strings.Count(strings.Join(names, " ")+" ", "a365 ") != 1 {
		t.Errorf("names = %v, want each once", names)
	}
}
