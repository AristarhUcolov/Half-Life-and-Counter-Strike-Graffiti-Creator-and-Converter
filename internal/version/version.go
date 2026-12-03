// Package version holds the program version. Release builds set it with
//
//	-ldflags "-X hlgraffiti/internal/version.Version=1.2.3"
package version

import "runtime/debug"

// Version of the program.
var Version = "1.0.0"

// String returns the version, marked as a development build when the
// source was changed after the last commit.
func String() string {
	if info, ok := debug.ReadBuildInfo(); ok {
		for _, s := range info.Settings {
			if s.Key == "vcs.modified" && s.Value == "true" {
				return Version + "-dev"
			}
		}
	}
	return Version
}
