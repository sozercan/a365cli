//go:build (darwin || linux) && cgo

package auth

import (
	"errors"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity/cache"
)

const tokenCacheSupported = true

// applyTokenCache enables persistent token cache backed by the OS credential store.
func applyTokenCache(dst *azidentity.Cache) (bool, error) {
	if persistentTokenCacheDisabled() {
		return false, nil
	}
	c, err := cache.New(&cache.Options{Name: persistentTokenCacheName})
	if err != nil {
		return false, err
	}
	*dst = c
	return true, nil
}

// clearTokenCaches deletes the named OS-backed caches. It reports false when
// this process may not touch them.
func clearTokenCaches(names []string) (bool, error) {
	if persistentTokenCacheDisabled() {
		return false, nil
	}
	var errs []error
	for _, name := range names {
		if err := clearPlatformTokenCache(name); err != nil {
			errs = append(errs, err)
		}
	}
	return true, errors.Join(errs...)
}
