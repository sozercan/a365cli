package auth

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/Azure/azure-sdk-for-go/sdk/azidentity"
	"github.com/sozercan/a365cli/internal/config"
)

// authRecordPath returns the path to the agent365 auth record JSON file.
func authRecordPath() (string, error) {
	return authRecordFilePath(config.AuthRecordFile)
}

// authRecordFilePath returns the path to a named auth record under ~/.a365.
func authRecordFilePath(name string) (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("get home dir: %w", err)
	}
	return filepath.Join(home, config.AuthRecordDir, name), nil
}

// SaveAuthRecord persists the agent365 authentication record to disk.
func SaveAuthRecord(record *azidentity.AuthenticationRecord) error {
	return SaveAuthRecordFile(config.AuthRecordFile, record)
}

// SaveAuthRecordFile persists an authentication record under ~/.a365/name.
func SaveAuthRecordFile(name string, record *azidentity.AuthenticationRecord) error {
	path, err := authRecordFilePath(name)
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("create auth dir: %w", err)
	}

	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal auth record: %w", err)
	}

	if err := os.WriteFile(path, data, 0o600); err != nil {
		return fmt.Errorf("write auth record: %w", err)
	}

	return nil
}

// LoadAuthRecord reads the cached agent365 authentication record from disk.
func LoadAuthRecord() (*azidentity.AuthenticationRecord, error) {
	return LoadAuthRecordFile(config.AuthRecordFile)
}

// LoadAuthRecordFile reads the auth record stored under ~/.a365/name.
func LoadAuthRecordFile(name string) (*azidentity.AuthenticationRecord, error) {
	path, err := authRecordFilePath(name)
	if err != nil {
		return nil, err
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}

	var record azidentity.AuthenticationRecord
	if err := json.Unmarshal(data, &record); err != nil {
		return nil, fmt.Errorf("unmarshal auth record: %w", err)
	}

	return &record, nil
}

// RemoveAuthRecord deletes the cached auth record and persistent token cache.
func RemoveAuthRecord() error {
	path, err := authRecordPath()
	if err != nil {
		return err
	}

	// Remove the agent365 and Work IQ auth record files.
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return fmt.Errorf("remove auth record: %w", err)
	}
	if workIQ, err := authRecordFilePath(config.WorkIQAuthRecordFile); err == nil {
		if err := os.Remove(workIQ); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("remove Work IQ auth record: %w", err)
		}
	}

	if err := clearTokenCache(); err != nil {
		return fmt.Errorf("remove token cache: %w", err)
	}

	return nil
}

// HasCachedAuth checks if there's a cached agent365 auth record on disk.
func HasCachedAuth() bool {
	return HasCachedAuthFile(config.AuthRecordFile)
}

// HasCachedAuthFile checks if the named auth record exists under ~/.a365.
func HasCachedAuthFile(name string) bool {
	path, err := authRecordFilePath(name)
	if err != nil {
		return false
	}
	_, err = os.Stat(path)
	return err == nil
}

// GetCachedUsername returns the username from the cached auth record, if any.
func GetCachedUsername() string {
	record, err := LoadAuthRecord()
	if err != nil {
		return ""
	}
	return record.Username
}

// GetCachedTenantID returns the tenant ID from the cached auth record, if any.
func GetCachedTenantID() string {
	record, err := LoadAuthRecord()
	if err != nil {
		return ""
	}
	return record.TenantID
}
