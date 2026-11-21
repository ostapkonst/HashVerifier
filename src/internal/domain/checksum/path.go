// Package checksum defines the path value stored in a checksum-file entry.
package checksum

// Path is a path in the checksum-file namespace. It is not a host filesystem path:
// callers that need to access a file must convert it explicitly to fs.CleanPath.
// The value is stored verbatim; checksum-format normalization is the caller's job.
type Path struct {
	value string
}

// FromTrusted wraps a non-empty path already produced by the parser or formatter.
func FromTrusted(raw string) Path {
	if raw == "" {
		return Path{}
	}

	return Path{value: raw}
}

// String returns the path exactly as it appears in the checksum entry.
func (p Path) String() string {
	return p.value
}
