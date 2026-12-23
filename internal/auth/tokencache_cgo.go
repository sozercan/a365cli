//go:build (darwin || linux) && cgo

package auth

import (
	"errors"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/Azure/azure-sdk-for-go/sdk/azidentity/cache"
)

const tokenCacheSupported = true

// applyTokenCache enables the persistent token cache backed by the OS
// credential store. It reports false when this process may not use it.
func applyTokenCache(dst *azidentity.Cache) (bool, error) {
	name := tokenCacheInUse()
	if name == "" {
		return false, nil
	}
	c, err := cache.New(&cache.Options{Name: name})
	if err != nil {
		return false, err
	}
	*dst = c
	return true, nil
}

// clearTokenCaches deletes the named OS-backed caches. It reports false when
// this process may not touch them.
func clearTokenCaches(names []string) (bool, error) {
	if tokenCacheInUse() == "" {
		return false, nil
	}
	var errs []error
	for _, name := range names {
		errs = append(errs, clearPlatformTokenCache(name))
	}
	return true, errors.Join(errs...)
}
