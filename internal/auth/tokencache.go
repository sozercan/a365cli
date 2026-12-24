package auth

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
)

// persistentTokenCacheName may be overridden at link time so development and
// release binaries don't compete for the same Keychain ACL.
var persistentTokenCacheName = "a365-dev"

const disablePersistentTokenCacheEnv = "A365_DISABLE_PERSISTENT_TOKEN_CACHE"

// tokenCacheInUse names the OS-backed cache this process keeps tokens in, or
// is empty when it keeps them in memory only.
func tokenCacheInUse() string {
	if !tokenCacheSupported || os.Getenv(disablePersistentTokenCacheEnv) == "1" {
		return ""
	}
	return persistentTokenCacheName
}

// tokenCacheNames returns the caches to clear on logout: the ones saved logins
// name, this build's own, and the two standard names, which logins saved by
// older versions used without recording it.
func tokenCacheNames(recorded []string) []string {
	names := slices.Concat(recorded, []string{persistentTokenCacheName, "a365", "a365-dev"})
	slices.Sort(names)
	return slices.DeleteFunc(slices.Compact(names), func(name string) bool { return name == UnknownTokenCache })
}

// removeFiles removes the files that exist.
func removeFiles(paths ...string) error {
	for _, path := range paths {
		if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	return nil
}

// removeCacheFiles removes what azidentity keeps on disk for a cache.
func removeCacheFiles(root, name string) error {
	base := filepath.Join(root, ".IdentityService", name)
	return removeFiles(base, base+".lockfile")
}
