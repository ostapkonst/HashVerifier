package fs

import (
	"errors"
	"fmt"
	"path/filepath"
)

// ErrEmptyPath is returned when a required path is empty.
var ErrEmptyPath = errors.New("empty path")

// CleanPath is a path normalized with filepath.Clean at a trust boundary. Its zero value
// represents an absent optional path; construct required paths with NewCleanPath.
type CleanPath struct {
	value string
}

// NewCleanPath returns raw normalized with filepath.Clean, rejecting an empty path.
func NewCleanPath(raw string) (CleanPath, error) {
	if raw == "" {
		return CleanPath{}, ErrEmptyPath
	}

	return CleanPath{value: filepath.Clean(raw)}, nil
}

// NewOptionalCleanPath returns a normalized path, or the zero CleanPath when raw is empty.
func NewOptionalCleanPath(raw string) CleanPath {
	if raw == "" {
		return CleanPath{}
	}

	return CleanPath{value: filepath.Clean(raw)}
}

// CleanPathFromTrusted normalizes an already-trusted host-path string (walker/parser output,
// filepath.Dir/Abs/Join/Rel results, paths read back from GTK models) without validating it;
// an empty input preserves the zero value. Use NewCleanPath when the path is required.
func CleanPathFromTrusted(raw string) CleanPath {
	if raw == "" {
		return CleanPath{}
	}

	return CleanPath{value: filepath.Clean(raw)}
}

// AbsIfDotPath makes a path absolute when its final component is "." or "..", so callers can
// derive siblings of relative dot directories; other paths are returned unchanged.
func AbsIfDotPath(path CleanPath) (CleanPath, error) {
	if path.IsZero() {
		return CleanPath{}, nil
	}

	switch filepath.Base(path.String()) {
	case ".", "..":
		absolute, err := filepath.Abs(path.String())
		if err != nil {
			return CleanPath{}, fmt.Errorf("resolve dot path %q: %w", path.String(), err)
		}

		return CleanPathFromTrusted(absolute), nil
	default:
		return path, nil
	}
}

// String returns the cleaned path.
func (p CleanPath) String() string {
	return p.value
}

// IsZero reports whether p is the absent optional path.
func (p CleanPath) IsZero() bool {
	return p.value == ""
}

// PathStrings returns the cleaned paths as plain strings for logging and display.
func PathStrings(paths []CleanPath) []string {
	out := make([]string, len(paths))

	for i, p := range paths {
		out[i] = p.String()
	}

	return out
}
