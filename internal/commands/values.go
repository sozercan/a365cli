package commands

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strings"
)

// NonEmpty is a string flag or argument that cannot be given empty: `--etag
// "$ETAG"` with ETAG unset is a mistake that would drop the guard. Its zero
// value therefore always means "not given".
type NonEmpty string

// UnmarshalText rejects an empty value while the command line is parsed.
func (s *NonEmpty) UnmarshalText(text []byte) error {
	if strings.TrimSpace(string(text)) == "" {
		return errors.New("must not be empty; leave it out if it does not apply")
	}
	*s = NonEmpty(text)
	return nil
}

// Limit is a maximum that a server takes. Zero or less leaves it to the server.
type Limit int

// IsZero omits an unlimited value from a tool's arguments (omitzero).
func (l Limit) IsZero() bool { return l <= 0 }

// lineCount counts lines, for previews that must not show the text itself.
func lineCount(text string) int {
	if text == "" {
		return 0
	}
	return strings.Count(text, "\n") + 1
}

// readFileBase64 reads a local file for upload and returns its base64
// encoding. It rejects non-regular files and files larger than maxBytes so
// oversized uploads fail before any request is sent.
func readFileBase64(path string, maxBytes int64) (string, error) {
	info, err := os.Stat(path)
	switch {
	case err != nil:
		return "", err
	case !info.Mode().IsRegular():
		return "", fmt.Errorf("%s is not a regular file", path)
	case info.Size() > maxBytes:
		return "", fmt.Errorf("%s is %d bytes; the server limit is %d bytes", path, info.Size(), maxBytes)
	}
	data, err := os.ReadFile(path)
	return base64.StdEncoding.EncodeToString(data), err
}

// jsonText is JSON that a server takes as text.
type jsonText string

// UnmarshalText rejects anything else while the command line is parsed.
func (t *jsonText) UnmarshalText(text []byte) error {
	if !json.Valid(text) {
		return errors.New("body is not valid JSON")
	}
	*t = jsonText(text)
	return nil
}

// jsonObject is a JSON object with at least one property.
type jsonObject struct{ properties object }

// UnmarshalText rejects anything else while the command line is parsed.
func (o *jsonObject) UnmarshalText(text []byte) error {
	o.properties = nil // else an option given twice would mix both values
	if err := json.Unmarshal(text, &o.properties); err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	if len(o.properties) == 0 {
		return errors.New("must contain at least one property")
	}
	return nil
}

// MarshalJSON sends the object itself.
func (o jsonObject) MarshalJSON() ([]byte, error) { return json.Marshal(o.properties) }
