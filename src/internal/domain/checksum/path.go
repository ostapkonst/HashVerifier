// Package checksum defines path values parsed from or written to checksum-file entries.
package checksum

// Path is a path in the checksum-file namespace. It is not a host filesystem path:
// callers that need to access a file must convert it explicitly to fs.CleanPath.
// The parser and formatter decide how the path is normalized before wrapping it.
type Path struct {
	value string
}

// FromTrusted wraps a non-empty path already produced by the parser or formatter; it performs
// no validation or normalization.
func FromTrusted(raw string) Path {
	if raw == "" {
		return Path{}
	}

	return Path{value: raw}
}

// String returns the stored checksum path.
func (p Path) String() string {
	return p.value
}
