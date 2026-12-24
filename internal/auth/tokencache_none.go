//go:build !cgo || (!darwin && !linux)

package auth

import "github.com/Azure/azure-sdk-for-go/sdk/azidentity"

// The OS credential store requires CGO, and is integrated for macOS and Linux
// only. In other builds tokens don't persist between CLI invocations: the auth
// record still selects the account, but a later process may require another
// explicit login.
const tokenCacheSupported = false

func applyTokenCache(*azidentity.Cache) (bool, error) { return false, nil }

// clearTokenCaches reports false: this build cannot reach the OS-backed caches
// that other builds keep tokens in.
func clearTokenCaches([]string) (bool, error) { return false, nil }
