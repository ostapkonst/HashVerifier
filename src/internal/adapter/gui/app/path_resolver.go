package app

import (
	"fmt"
	"os"

	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// PathType classifies a filesystem path passed via CLI or drag-and-drop.
type PathType int

// PathType values: invalid (missing/empty), directory, or file.
const (
	PathTypeInvalid PathType = iota
	PathTypeDirectory
	PathTypeFile
)

// PathResolver normalizes a path string and reports its type.
type PathResolver struct{}

// NewPathResolver returns a zero-state PathResolver ready for Resolve.
func NewPathResolver() *PathResolver {
	return &PathResolver{}
}

// Resolve classifies path so the caller can route it to Generate, Verify, or Hash without re-doing the stat.
//
// An empty path means the caller has nothing to route — the GUI keeps the tab restored
// from settings. Relative dot directories (".", "..", "../..") are expanded to absolute
// paths so downstream code can show a meaningful entryDir label and derive a sibling output.
func (pr *PathResolver) Resolve(path string) (PathType, fs.CleanPath, error) {
	if path == "" {
		return PathTypeInvalid, fs.CleanPath{}, nil
	}

	cleanPath := fs.NewOptionalCleanPath(path)

	resolved, err := fs.AbsIfDotPath(cleanPath)
	if err != nil {
		return PathTypeInvalid, fs.CleanPath{}, err
	}

	if resolved != cleanPath {
		return PathTypeDirectory, resolved, nil
	}

	pathType, err := pr.ResolvePath(resolved)
	if err != nil {
		return PathTypeInvalid, fs.CleanPath{}, err
	}

	return pathType, resolved, nil
}

// ResolvePath classifies an already-normalized path without re-cleaning it.
func (pr *PathResolver) ResolvePath(path fs.CleanPath) (PathType, error) {
	if path.IsZero() {
		return PathTypeInvalid, nil
	}

	fileInfo, err := os.Stat(path.String())
	if err != nil {
		return PathTypeInvalid, fmt.Errorf("failed to access path: %w", err)
	}

	if fileInfo.IsDir() {
		return PathTypeDirectory, nil
	}

	return PathTypeFile, nil
}
