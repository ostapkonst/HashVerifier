// Package flatpak detects the Flatpak runtime via /.flatpak-info and parses the [Application]
// name and [Context] filesystems entries.
package flatpak

import (
	"os"
	"strings"
)

const flatpakInfoPath = "/.flatpak-info"

// IsRunningInFlatpak reports whether the process is sandboxed via Flatpak.
func IsRunningInFlatpak() bool {
	info, err := os.Stat(flatpakInfoPath)
	if err != nil {
		return false
	}

	return !info.IsDir()
}

// GetAppID returns the running application ID from [Application] name=, or "" when unavailable.
func GetAppID() string {
	data, err := os.ReadFile(flatpakInfoPath)
	if err != nil {
		return ""
	}

	return parseAppID(string(data))
}

// HasFullHostAccess reports whether [Context] filesystems= grants read-write access to the host.
func HasFullHostAccess() bool {
	return hasFullHostAccess(GetFilesystems())
}

// GetFilesystems returns the sandbox-exposed paths from [Context] filesystems=, or nil when unset.
func GetFilesystems() []string {
	data, err := os.ReadFile(flatpakInfoPath)
	if err != nil {
		return nil
	}

	var filesystems []string

	inContextSection := false

	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inContextSection = line == "[Context]"
			continue
		}

		if inContextSection && strings.HasPrefix(line, "filesystems=") {
			value := strings.TrimPrefix(line, "filesystems=")
			for _, fs := range strings.Split(value, ";") {
				fs = strings.TrimSpace(fs)
				if fs != "" {
					filesystems = append(filesystems, fs)
				}
			}

			break
		}
	}

	return filesystems
}

func hasFullHostAccess(filesystems []string) bool {
	for _, filesystem := range filesystems {
		if filesystem == "host" {
			return true
		}
	}

	return false
}

func parseAppID(data string) string {
	inApplicationSection := false

	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "[") {
			inApplicationSection = line == "[Application]"
			continue
		}

		if inApplicationSection && strings.HasPrefix(line, "name=") {
			return strings.TrimSpace(strings.TrimPrefix(line, "name="))
		}
	}

	return ""
}
