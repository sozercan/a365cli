package auth

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/Azure/azure-sdk-for-go/sdk/azcore"
)

const capturedURLFile = "auth-url"

// linuxLaunchers are the commands the underlying browser package resolves from
// PATH on Linux. On macOS it is "open".
var linuxLaunchers = []string{"xdg-open", "x-www-browser", "www-browser"}

// AuthenticateWithoutBrowser runs the interactive browser (auth code + PKCE)
// flow without launching a local browser. The sign-in URL is passed to
// showURL so the user can open it in a browser on another machine. The
// redirect back to http://localhost:<port> must reach this host, for example
// through SSH port forwarding, so pair it with CredentialOptions.RedirectPort.
func (c *Credential) AuthenticateWithoutBrowser(ctx context.Context, showURL func(string)) (azcore.AccessToken, error) {
	dir, restore, err := installBrowserShim()
	if err != nil {
		return azcore.AccessToken{}, fmt.Errorf("prepare sign-in URL capture: %w", err)
	}
	defer restore()

	watchCtx, stopWatching := context.WithCancel(ctx)
	var wg sync.WaitGroup
	wg.Go(func() {
		if u, err := waitForCapturedURL(watchCtx, filepath.Join(dir, capturedURLFile)); err == nil {
			showURL(u)
		}
	})
	defer wg.Wait()
	defer stopWatching()
	return c.Authenticate(ctx)
}

// installBrowserShim prepends a temp directory to PATH containing stand-in
// browser launchers that record the URL they are asked to open instead of
// opening it. The returned function restores PATH and removes the directory.
func installBrowserShim() (dir string, restore func(), err error) {
	if runtime.GOOS == "windows" {
		return "", nil, errors.New("not supported on Windows")
	}
	dir, err = os.MkdirTemp("", "a365-login-")
	if err != nil {
		return "", nil, err
	}
	oldPath, hadPath := os.LookupEnv("PATH")
	restore = func() {
		if hadPath {
			_ = os.Setenv("PATH", oldPath)
		} else {
			_ = os.Unsetenv("PATH")
		}
		_ = os.RemoveAll(dir)
	}
	path := dir
	if oldPath != "" {
		path += string(os.PathListSeparator) + oldPath
	}
	if err := cmp.Or(writeBrowserShims(dir), os.Setenv("PATH", path)); err != nil {
		restore()
		return "", nil, err
	}
	return dir, restore, nil
}

func writeBrowserShims(dir string) error {
	if strings.ContainsRune(dir, '\'') {
		return fmt.Errorf("unsupported temp dir path %q", dir)
	}
	// Write to a temp file then rename so readers never see a partial URL.
	// printf is a shell builtin; "command -p" resolves mv from the standard
	// utility path so the shim works even when the caller's PATH is empty.
	script := fmt.Sprintf("#!/bin/sh\nprintf '%%s' \"$1\" > '%[1]s.tmp' && command -p mv '%[1]s.tmp' '%[1]s'\n", filepath.Join(dir, capturedURLFile))
	for _, name := range append([]string{"open"}, linuxLaunchers...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil { //nolint:gosec // executable shim in a private temp dir
			return err
		}
	}
	return nil
}

func waitForCapturedURL(ctx context.Context, path string) (string, error) {
	for {
		if data, _ := os.ReadFile(path); len(data) > 0 {
			return strings.TrimSpace(string(data)), nil
		}
		select {
		case <-ctx.Done():
			return "", ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
}
