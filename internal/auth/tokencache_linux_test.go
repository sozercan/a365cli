//go:build linux && cgo

package auth

import (
	"os"
	"path/filepath"
	"testing"
)

// Logout must delete the azidentity cache file even where libsecret is
// unavailable (common on headless machines); it must not fail on it.
func TestClearPlatformTokenCacheRemovesFilesWithoutLibsecret(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", dir)
	name := "a365-test-cache"
	base := filepath.Join(dir, ".IdentityService", name)
	paths := []string{base, base + ".lockfile"}
	if err := os.MkdirAll(filepath.Dir(paths[0]), 0o700); err != nil {
		t.Fatal(err)
	}
	for _, p := range paths {
		if err := os.WriteFile(p, []byte("cache"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if err := clearPlatformTokenCache(name); err != nil {
		t.Fatalf("clearPlatformTokenCache: %v", err)
	}
	for _, p := range paths {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("%s still exists (err=%v)", p, err)
		}
	}

	// A second logout with nothing cached is still a success.
	if err := clearPlatformTokenCache(name); err != nil {
		t.Fatalf("clearPlatformTokenCache on an empty cache: %v", err)
	}
}
