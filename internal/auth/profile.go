package auth

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"slices"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"

	"github.com/sozercan/a365cli/internal/config"
)

// Profile is one way to sign in: a client application, the API it gets tokens
// for, and where the resulting login is saved.
type Profile struct {
	// Label prefixes messages about the profile; empty for the regular one.
	Label string
	// ClientID is the Entra application that signs in.
	ClientID string
	// Scope is the token scope to request.
	Scope string
	// RecordFile names the saved login under ~/.a365. Logins belong to a
	// client, so each profile has its own.
	RecordFile string
	// LoginCommand is the command that signs in to the profile.
	LoginCommand string
}

// GatewayProfile is the regular sign-in, for the agent365 gateway. An empty
// clientID selects the default client.
func GatewayProfile(clientID string) Profile {
	return Profile{
		ClientID:     cmp.Or(clientID, config.DefaultClientID),
		Scope:        config.DefaultScope,
		RecordFile:   config.AuthRecordFile,
		LoginCommand: "a365 auth login",
	}
}

// WorkIQProfile is the dedicated Work IQ sign-in ('auth login --workiq').
func WorkIQProfile() Profile {
	return Profile{
		Label:        "Work IQ ",
		ClientID:     config.WorkIQClientID(),
		Scope:        config.WorkIQScope,
		RecordFile:   config.WorkIQAuthRecordFile,
		LoginCommand: "a365 auth login --workiq",
	}
}

// ErrNotSignedIn reports that a profile has no saved login. Signing in is always
// an explicit 'a365 auth login'.
var ErrNotSignedIn = errors.New("authentication required — run 'a365 auth login' first")

// Login is a saved sign-in: which account was selected, and where its tokens
// are. It holds no tokens, so a saved login is not proof of a usable one.
type Login struct {
	azidentity.AuthenticationRecord
	loginDetails
}

// loginDetails is what a365 adds to azidentity's record. Logins saved by older
// versions have none of it.
type loginDetails struct {
	// RequestedTenant is the tenant setting the sign-in used: a GUID, a
	// domain, an alias, or empty. The record's TenantID is the directory it
	// resolved to.
	RequestedTenant string `json:"requestedTenant,omitempty"`
	// TokenCache names the OS-backed cache that holds the tokens. It is empty
	// when they were kept in memory only, and nil when unknown.
	TokenCache *string `json:"tokenCache,omitempty"`
}

// MarshalJSON writes azidentity's record with a365's details beside it, so
// older versions of a365 can still read the file.
func (l Login) MarshalJSON() ([]byte, error) {
	return json.Marshal(struct {
		azidentity.AuthenticationRecord
		Details loginDetails `json:"a365"`
	}{l.AuthenticationRecord, l.loginDetails})
}

// UnmarshalJSON reads a login, with or without a365's details.
func (l *Login) UnmarshalJSON(data []byte) error {
	extra := struct {
		Details *loginDetails `json:"a365"`
	}{&l.loginDetails}
	return cmp.Or(json.Unmarshal(data, &l.AuthenticationRecord), json.Unmarshal(data, &extra))
}

// Login reads the profile's saved login. It returns ErrNotSignedIn when there
// is none, and another error when the saved login cannot be used.
func (p Profile) Login() (*Login, error) {
	data, err := config.ReadFile(p.RecordFile)
	if errors.Is(err, os.ErrNotExist) {
		return nil, ErrNotSignedIn
	}
	if err != nil {
		return nil, fmt.Errorf("read auth record: %w", err)
	}
	var login Login
	if err := json.Unmarshal(data, &login); err != nil {
		return nil, fmt.Errorf("saved %slogin is invalid — run 'a365 auth logout' then '%s': %w", p.Label, p.LoginCommand, err)
	}
	return &login, nil
}

// SavedElsewhere reports whether the login's tokens are known to be in a cache
// this build does not read, so this build needs a sign-in of its own.
func (l *Login) SavedElsewhere() bool {
	return l.TokenCache != nil && *l.TokenCache != "" && *l.TokenCache != tokenCacheInUse()
}

// UnknownTokenCache stands for the cache of a login that did not record one.
const UnknownTokenCache = "(unknown)"

// Logout removes every saved login and its tokens. This build may be unable
// to clear the OS-backed cache that another build used; left then names the
// caches whose tokens remain, or UnknownTokenCache when an older login did not
// say where its tokens are. It returns ErrNotSignedIn when there was nothing to
// remove that this build knows of.
func Logout() (left []string, err error) {
	signedIn := false
	for _, p := range []Profile{GatewayProfile(""), WorkIQProfile()} {
		login, err := p.Login()
		if errors.Is(err, ErrNotSignedIn) {
			continue
		}
		signedIn = true
		switch {
		case err != nil || login.TokenCache == nil:
			left = append(left, UnknownTokenCache)
		case *login.TokenCache != "":
			left = append(left, *login.TokenCache)
		}
		path, err := config.Path(p.RecordFile)
		if err != nil {
			return nil, err
		}
		if err := removeFiles(path); err != nil {
			return nil, fmt.Errorf("remove %sauth record: %w", p.Label, err)
		}
	}
	slices.Sort(left)
	left = slices.Compact(left)

	cleared, err := clearTokenCaches(tokenCacheNames(left))
	switch {
	case err != nil:
		return nil, fmt.Errorf("remove token cache: %w", err)
	case cleared:
		return nil, nil
	case !signedIn:
		return nil, ErrNotSignedIn
	default:
		return left, nil
	}
}
