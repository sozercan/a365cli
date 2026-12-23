//go:build darwin && cgo

package auth

import (
	"context"
	"os"

	"github.com/AzureAD/microsoft-authentication-extensions-for-go/cache/accessor"
)

func clearPlatformTokenCache(name string) error {
	storage, err := accessor.New(name, accessor.WithAccount("MSALCache"))
	if err != nil {
		return err
	}
	if err := storage.Delete(context.Background()); err != nil {
		return err
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	return removeCacheFiles(home, name)
}
