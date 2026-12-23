//go:build cgo && !darwin && !linux

package auth

import "github.com/Azure/azure-sdk-for-go/sdk/azidentity"

const tokenCacheSupported = false

// applyTokenCache is a no-op on platforms where the OS-backed cache
// integration is not implemented yet.
func applyTokenCache(_ *azidentity.Cache) (bool, error) {
	return false, nil
}

// clearTokenCaches reports false: this build cannot reach the OS-backed caches
// that other builds keep tokens in.
func clearTokenCaches(_ []string) (bool, error) { return false, nil }
