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

func persistentTokenCacheDisabled() bool {
	return os.Getenv(disablePersistentTokenCacheEnv) == "1"
}

// tokenCacheInUse names the OS-backed cache this process keeps tokens in, or
// is empty when it keeps them in memory only.
func tokenCacheInUse() string {
	if !tokenCacheSupported || persistentTokenCacheDisabled() {
		return ""
	}
	return persistentTokenCacheName
}

// tokenCacheNamesForCleanup returns the caches to clear on logout: the ones
// saved logins name, this build's own, and the two standard names, which
// logins saved by older versions used without recording it.
func tokenCacheNamesForCleanup(recorded ...string) []string {
	var names []string
	for _, name := range append(recorded, persistentTokenCacheName, "a365", "a365-dev") {
		if !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

func removeFileIfExists(path string) error {
	err := os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

func identityServiceArtifactPaths(cacheRoot, name string) []string {
	base := filepath.Join(cacheRoot, ".IdentityService", name)
	return []string{base, base + ".lockfile"}
}
