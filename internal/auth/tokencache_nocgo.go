//go:build !cgo

package auth

import (
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
)

const tokenCacheSupported = false

// applyTokenCache is a no-op when CGO is disabled. The OS credential store
// requires CGO, so tokens won't persist across CLI invocations. The auth
// record still selects the account, but a later process may require another
// explicit login.
func applyTokenCache(_ *azidentity.Cache) (bool, error) {
	return false, nil
}

// clearTokenCaches reports false: this build cannot reach the OS-backed caches
// that other builds keep tokens in.
func clearTokenCaches(_ []string) (bool, error) { return false, nil }
