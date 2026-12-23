package commands

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// A command must tell a value that was not given from one that was given
// empty: `--body ""` clears a body, while `--etag "$ETAG"` with ETAG unset is
// a mistake that would drop the guard. Two field types express that:
//
//   - *string (and a nil []string) for a value that may be set to empty;
//   - NonEmpty for an ID, URL, ETag, or anything else empty text cannot name.

// NonEmpty is a string flag or argument that cannot be given empty. Its zero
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

// SetNonEmpty adds an argument if its value was given.
func SetNonEmpty(args map[string]any, name string, value NonEmpty) {
	if value != "" {
		args[name] = string(value)
	}
}

// SetGiven adds an argument if its value was given, even if it is empty.
func SetGiven[T any](args map[string]any, name string, value *T) {
	if value != nil {
		args[name] = *value
	}
}

// SetList adds a list argument if any value was given: `--cc ""` gives an
// empty list, while leaving --cc out gives none.
func SetList(args map[string]any, name string, values []string) {
	if values != nil {
		args[name] = values
	}
}

// Changes builds an update from the fields that were given. target holds the
// arguments that say what to update. With no field given there is nothing to
// do, which is an error rather than a successful update of nothing.
func Changes(target map[string]any, set func(args map[string]any), flags string) (map[string]any, error) {
	args := maps.Clone(target)
	set(args)
	if len(args) == len(target) {
		return nil, fmt.Errorf("nothing to update; pass %s", flags)
	}
	return args, nil
}

// SortedKeys returns the keys of m in order. It is never nil, so that an empty
// list stays a list in JSON.
func SortedKeys(m map[string]any) []string {
	return append([]string{}, slices.Sorted(maps.Keys(m))...)
}

// Length returns the length of an optional value, for previews that must not
// show the value itself.
func Length(value *string) int {
	if value == nil {
		return 0
	}
	return len(*value)
}

// IfUnchanged describes an ETag guard in an operation's summary, so a preview
// or a confirmation shows whether the change is conditional. "*" matches any
// ETag, so it guards nothing.
func IfUnchanged(etag NonEmpty) string {
	if etag == "" || etag == "*" {
		return ""
	}
	return fmt.Sprintf(", only if its ETag is still %s", string(etag))
}
