// Package version holds the build's version.
package version

// Set via ldflags at build time.
var (
	Version = "dev"
	Commit  = "unknown"
)
