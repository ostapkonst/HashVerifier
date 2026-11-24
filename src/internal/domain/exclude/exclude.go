// Package exclude evaluates user-supplied path rules against files discovered during generate.
// A Rule is built once via ParseRule and stored as a CleanPath after filepath.Clean (OS-aware
// "./" and ".." resolution; no separator conversion). All consumers — CLI, GUI dialog, generator — share
// that single normalization so every consumer observes identical matching semantics on a
// given platform. A rule matches a top-level tree entry by name (the entry itself, and its
// contents if it's a directory), or one exact relative path when it contains a separator.
// Component-aware matching means "build" excludes "build/x" but not "build-tools/x". Case
// handling follows the host OS convention: rules and walked paths are case-folded on Windows
// and macOS, kept literal on Linux. This is not a per-volume filesystem check.
// Path separator used in component-aware prefix matching is the platform's native one
// (filepath.Clean("/") returns "/" on Linux/macOS and "\" on Windows), so rule and walked
// path compare correctly without any separator conversion on either side.
package exclude

import (
	"errors"
	"path/filepath"
	"strings"

	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// ErrExcludedByUser is the sentinel error returned when a file matches an exclude rule; the
// generate flow turns its text into the result's informational Note.
var ErrExcludedByUser = errors.New("excluded by user")

// ErrInvalidRule reports an empty or degenerate exclude entry (e.g. "", ".", "..") or an absolute path.
var ErrInvalidRule = errors.New("invalid exclude rule")

// Rule is one immutable exclude pattern in canonical form: cleaned, no leading "./" or ".".
// The fields are unexported to keep the invariant: the only way to obtain a valid Rule is
// ParseRule. One path component cannot be both a file and a directory on any supported
// filesystem, so a single rule covers either case at the same path level.
type Rule struct {
	path fs.CleanPath
}

// ParseRule builds a Rule from raw. Only filepath.Clean is applied — no separator
// conversion (no \→/, no ToSlash): user input is taken as-is after OS-aware "./" and ".."
// resolution. Absolute paths are rejected on every platform. Case handling is delegated to
// MatchesCanonical via fs.CaseFold, applying the same host OS convention (folded on
// Windows/macOS, literal on Linux).
func ParseRule(raw string) (Rule, error) {
	p := filepath.Clean(raw)

	if p == "." || p == ".." {
		return Rule{}, ErrInvalidRule
	}

	if filepath.IsAbs(p) {
		return Rule{}, ErrInvalidRule
	}

	return Rule{path: fs.CleanPathFromTrusted(p)}, nil
}

// String returns the canonical textual form.
func (r Rule) String() string {
	return r.path.String()
}

// RuleStrings renders rules in their canonical form, for logging and display.
func RuleStrings(rules []Rule) []string {
	out := make([]string, len(rules))

	for i, r := range rules {
		out[i] = r.String()
	}

	return out
}

// MatchesCanonical reports whether an already-canonicalized rel path (per normalizeRel)
// satisfies the rule; avoids re-cleaning when the caller holds a Matcher with many rules.
func (r Rule) MatchesCanonical(clean fs.CleanPath) bool {
	if clean.IsZero() {
		return false
	}

	cleanText := fs.CaseFold(clean.String())
	target := fs.CaseFold(r.path.String())

	// filepath.Clean("/") yields the platform's native path separator ("/" on Linux/macOS,
	// "\" on Windows), so component-aware prefix matching works for walked paths regardless of
	// which separator the host uses.
	sep := filepath.Clean("/")

	// Component-aware prefix: "build" matches "build" and "build/x", but not "build-tools/x".
	return cleanText == target || strings.HasPrefix(cleanText, target+sep)
}

// Matcher evaluates canonical Rules against rel paths discovered during a walk; a nil receiver is safe.
type Matcher struct {
	rules []Rule // canonical rules; the query path is folded per the host OS convention at match time
}

// NewMatcher builds a Matcher from canonical Rules.
func NewMatcher(rules []Rule) *Matcher {
	return &Matcher{rules: rules}
}

// IsExcluded reports whether relPath is excluded; a nil receiver returns false.
func (m *Matcher) IsExcluded(relPath fs.CleanPath) bool {
	if m == nil || len(m.rules) == 0 {
		return false
	}

	clean := normalizeRel(relPath)
	if clean.IsZero() {
		return false
	}

	for _, r := range m.rules {
		if r.MatchesCanonical(clean) {
			return true
		}
	}

	return false
}

// normalizeRel cleans a walked rel path via filepath.Clean only — no separator conversion,
// no case folding (that happens inside MatchesCanonical). A leading "./" cannot survive
// filepath.Clean; "." maps to "" (degenerate, rejected by the caller).
func normalizeRel(p fs.CleanPath) fs.CleanPath {
	p = fs.CleanPathFromTrusted(filepath.Clean(p.String()))

	if p.String() == "." {
		return fs.CleanPath{}
	}

	return p
}
