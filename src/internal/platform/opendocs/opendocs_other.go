//go:build !darwin

package opendocs

import "github.com/ostapkonst/HashVerifier/internal/platform/fs"

// Install is a no-op outside macOS: there is no LaunchServices open-documents channel.
func Install(func(fs.CleanPath)) {}
