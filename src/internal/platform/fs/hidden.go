package fs

import (
	"path/filepath"
	"sync"
)

// HiddenChecker reports whether entries under root are hidden by the host platform's convention,
// memoizing per-directory verdicts so a tree walk pays at most one lookup per directory rather
// than one per file (relevant on Windows, where hidden is a file attribute set on any ancestor).
// Safe for concurrent use.
type HiddenChecker struct {
	root CleanPath

	mu   sync.Mutex
	dirs map[CleanPath]bool // relative dir -> hidden (itself or an ancestor)
}

// NewHiddenChecker returns a checker for entries under root.
func NewHiddenChecker(root CleanPath) *HiddenChecker {
	return &HiddenChecker{root: root, dirs: make(map[CleanPath]bool)}
}

// IsHidden reports whether relPath is hidden: its final component is hidden, or any parent
// directory is. relPath is a clean relative path (filepath.Rel output or a directory entry
// name); root itself is never evaluated, so a hidden root does not hide its whole tree.
// A nil receiver is safe and reports false, mirroring exclude.Matcher.
func (h *HiddenChecker) IsHidden(relPath CleanPath) bool {
	if h == nil || relPath.IsZero() {
		return false
	}

	if h.dirHidden(CleanPathFromTrusted(filepath.Dir(relPath.String()))) {
		return true
	}

	return hiddenComponent(CleanPathFromTrusted(filepath.Join(h.root.String(), relPath.String())))
}

func (h *HiddenChecker) dirHidden(relDir CleanPath) bool {
	h.mu.Lock()
	defer h.mu.Unlock()

	return h.dirHiddenLocked(relDir)
}

// dirHiddenLocked reports whether relDir or any ancestor is hidden. relDir is always clean
// (filepath.Dir output), so it is keyed as-is.
func (h *HiddenChecker) dirHiddenLocked(relDir CleanPath) bool {
	if relDir.IsZero() || relDir.String() == "." {
		return false
	}

	if hidden, ok := h.dirs[relDir]; ok {
		return hidden
	}

	parent := CleanPathFromTrusted(filepath.Dir(relDir.String()))
	hidden := h.dirHiddenLocked(parent) || hiddenComponent(CleanPathFromTrusted(filepath.Join(h.root.String(), relDir.String())))
	h.dirs[relDir] = hidden

	return hidden
}
