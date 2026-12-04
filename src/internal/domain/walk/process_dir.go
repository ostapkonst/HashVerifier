// Package walk enumerates files under a directory tree using godirwalk and renders checksum-file lines.
package walk

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/karrick/godirwalk"

	"github.com/ostapkonst/HashVerifier/internal/domain/algorithm"
	"github.com/ostapkonst/HashVerifier/internal/domain/checksum"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// SkippedEntry pairs a path WalkDir had to skip with the underlying error (permission, not-exist, etc.).
type SkippedEntry struct {
	Path fs.CleanPath
	Err  error
}

// WalkResult is what WalkDir returns: the files it could list and the entries it had to skip
// because of permission or not-exist errors (other errors halt the walk and surface as err).
type WalkResult struct {
	Files   []fs.CleanPath
	Skipped []SkippedEntry
}

// WalkDir lists files under path and honors ctx cancellation. followSymbolicLinks controls whether symlink
// entries participate: when true, file symlinks are hashed and directory symlinks are descended into; when
// false, symlink entries are excluded entirely. sortPaths=true returns files in natural component order;
// false lets godirwalk yield them in its native (faster) order. Broken symlinks are passed through for
// per-file hashing-guard classification. Other errors halt the walk and surface as err.
func WalkDir(ctx context.Context, path fs.CleanPath, followSymbolicLinks, sortPaths bool) (WalkResult, error) {
	var result WalkResult

	// godirwalk Lstats the root when followSymbolicLinks is false (walk.go:227-238), so a symlinked root
	// would be rejected as "cannot Walk non-directory". Resolve the root, walk it, then re-prefix the
	// user-given root segment back onto entries so checksum paths keep the name the user provided.
	root, err := filepath.EvalSymlinks(path.String())
	if err != nil {
		return WalkResult{}, fmt.Errorf("resolve root %s: %w", path.String(), err)
	}

	reRootEntries := root != path.String()

	err = godirwalk.Walk(root, &godirwalk.Options{
		FollowSymbolicLinks: followSymbolicLinks,
		Unsorted:            !sortPaths,

		Callback: func(path string, de *godirwalk.Dirent) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			default:
			}

			if de.IsSymlink() {
				return symlinkCallback(path, followSymbolicLinks, &result)
			}

			// Only plain directories remain here: symlinks were dispatched above.
			if de.IsDir() {
				return nil
			}

			result.Files = append(result.Files, fs.CleanPathFromTrusted(path))

			return nil
		},

		ErrorCallback: func(p string, err error) godirwalk.ErrorAction {
			select {
			case <-ctx.Done():
				return godirwalk.Halt
			default:
			}

			if errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrNotExist) {
				result.Skipped = append(result.Skipped, SkippedEntry{Path: fs.CleanPathFromTrusted(p), Err: err})
				return godirwalk.SkipNode
			}

			return godirwalk.Halt
		},
	})

	select {
	case <-ctx.Done():
		return WalkResult{}, fmt.Errorf("walk %s: %w", path.String(), ctx.Err())
	default:
	}

	if err != nil {
		return WalkResult{}, fmt.Errorf("walk %s: %w", path.String(), err)
	}

	if reRootEntries {
		result.Files = reRootPaths(result.Files, root, path)
		result.Skipped = reRootSkipped(result.Skipped, root, path)
	}

	if sortPaths {
		sort.SliceStable(result.Files, func(i, j int) bool {
			return fs.NaturalPathCompare(result.Files[i].String(), result.Files[j].String()) < 0
		})
	}

	return result, nil
}

// reRootPaths replaces the resolved root segment with the user-given one so entries keep the provided root's name.
func reRootPaths(paths []fs.CleanPath, resolvedRoot string, originalRoot fs.CleanPath) []fs.CleanPath {
	for i, p := range paths {
		if rel, err := filepath.Rel(resolvedRoot, p.String()); err == nil {
			paths[i] = fs.CleanPathFromTrusted(filepath.Join(originalRoot.String(), rel))
		}
	}

	return paths
}

// reRootSkipped applies the same root-name substitution to walk-skipped entries so warnings match checksum entry naming.
func reRootSkipped(skipped []SkippedEntry, resolvedRoot string, originalRoot fs.CleanPath) []SkippedEntry {
	for i := range skipped {
		if rel, err := filepath.Rel(resolvedRoot, skipped[i].Path.String()); err == nil {
			skipped[i].Path = fs.CleanPathFromTrusted(filepath.Join(originalRoot.String(), rel))
		}
	}

	return skipped
}

// symlinkCallback classifies one symlink entry: skips the whole node when not following, appends file-symlinks
// to Files when following, and lets godirwalk descend into directory symlinks. Broken targets are passed through
// to Files when following so the per-file hashing guard classifies them; godirwalk.SkipThis elsewhere ends the
// node cleanly without involving the walk ErrorCallback (no double-report).
func symlinkCallback(path string, followSymbolicLinks bool, result *WalkResult) error {
	if !followSymbolicLinks {
		return godirwalk.SkipThis
	}

	info, err := os.Stat(path)
	if err != nil {
		// Broken target: hand the entry to the normal pipeline; the hashing guard (ensureRegularFile)
		// rejects it with the underlying stat error, surfacing an explicit GenFailed entry instead of a
		// walker-level skip that would be invisible in the checksum statistics.
		result.Files = append(result.Files, fs.CleanPathFromTrusted(path))

		// SkipThis instead of nil: godirwalk's follow-stat (walk.go:293) would otherwise re-fire the
		// ErrorCallback with the same ENOENT/ELOOP and duplicate the classification in Skipped.
		//nolint:nilerr // intentional: the stat failure is deferred to the hashing stage on purpose.
		return godirwalk.SkipThis
	}

	if info.IsDir() {
		return nil
	}

	result.Files = append(result.Files, fs.CleanPathFromTrusted(path))

	return nil
}

// GetPrefixForFilesInChecksum returns the checksum-path prefix to prepend to entries: the source
// directory's name when the checksum file sits in the source directory's parent directory
// (a sibling of it), and the source directory's absolute path in every other case.
func GetPrefixForFilesInChecksum(folder, file fs.CleanPath) (checksum.Path, error) {
	absFolder, err := filepath.Abs(folder.String())
	if err != nil {
		return checksum.Path{}, fmt.Errorf("failed to get absolute path for folder: %w", err)
	}

	absFile, err := filepath.Abs(file.String())
	if err != nil {
		return checksum.Path{}, fmt.Errorf("failed to get absolute path for file: %w", err)
	}

	same, err := fs.SameFile(fs.CleanPathFromTrusted(filepath.Dir(absFolder)), fs.CleanPathFromTrusted(filepath.Dir(absFile)))
	if err != nil {
		return checksum.Path{}, fmt.Errorf("failed to compare parent directories: %w", err)
	}

	if same {
		return checksum.FromTrusted(filepath.Base(absFolder)), nil
	}

	return checksum.FromTrusted(absFolder), nil
}

// FormatLine renders one checksum-file line: path-first for CRC32/SFV, hash-first (`*path`) for *SUMS.
func FormatLine(relPath checksum.Path, hashStr string, algoType algorithm.Algorithm) string {
	switch algoType {
	case algorithm.CRC32:
		return fmt.Sprintf("%s %s", relPath.String(), hashStr)
	default:
		return fmt.Sprintf("%s *%s", hashStr, relPath.String())
	}
}
