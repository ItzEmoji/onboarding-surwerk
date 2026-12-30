// Package version holds what the release build embeds about itself.
package version

import "strings"

// The release build sets these values with -ldflags, see tools/dist.
var (
	Version = "dev"
	Commit  = ""
	Date    = "" // of the build, in UTC
)

// Text describes the build for people, for example in a bug report.
func Text() string {
	if Version == "dev" {
		return "Development build"
	}
	return strings.TrimSpace("Version " + strings.TrimPrefix(Version, "v") + "\nCommit " + Commit + "\nBuilt " + Date)
}
