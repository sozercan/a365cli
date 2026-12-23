//go:build linux && cgo

package auth

import (
	"context"
	"os"
	"path/filepath"

	"github.com/AzureAD/microsoft-authentication-extensions-for-go/cache/accessor"
)

// clearPlatformTokenCache deletes a persistent token cache. On Linux,
// azidentity stores the cache as an encrypted file under
// $XDG_CACHE_HOME/.IdentityService (key in the kernel keyring), so removing
// that file is what signs the user out. libsecret is not required: it is
// usually absent on headless machines, so clearing a libsecret entry left by
// older builds is best-effort.
func clearPlatformTokenCache(name string) error {
	dir := os.Getenv("XDG_CACHE_HOME")
	if dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return err
		}
		dir = filepath.Join(home, ".cache")
	}
	if err := removeCacheFiles(dir, name); err != nil {
		return err
	}
	if storage, err := accessor.New(name); err == nil {
		_ = storage.Delete(context.Background())
	}
	return nil
}
