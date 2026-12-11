package commands

import (
	"encoding/base64"
	"fmt"
	"os"
)

// ReadFileBase64 reads a local file for upload and returns its base64
// encoding. It rejects non-regular files and files larger than maxBytes so
// oversized uploads fail before any request is sent.
func ReadFileBase64(path string, maxBytes int64) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	if info.Size() > maxBytes {
		return "", fmt.Errorf("%s is %d bytes; the server limit is %d bytes", path, info.Size(), maxBytes)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(data), nil
}
