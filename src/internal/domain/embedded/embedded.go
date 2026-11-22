// Package embedded parses and rewrites checksum-bearing file names according to a configurable
// layout; the default is the bracketed convention (e.g. filename [1a2b3c4d].ext). The embedded
// checksum is CRC-32 (8 hex digits).
package embedded

import (
	"errors"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// Name-format placeholders: the stem, the checksum, and the extension with its leading dot.
const (
	nameFormatFilename = "%FILENAME"
	nameFormatHash     = "%HASH"
	nameFormatDotExt   = "%DOTEXT"
)

// DefaultNameFormat is the layout of a checksum-bearing file name: %FILENAME is the stem
// (base name without the extension), %HASH the CRC-32 checksum, and %DOTEXT the extension
// including its leading dot (empty when the name has none).
const DefaultNameFormat = nameFormatFilename + " [" + nameFormatHash + "]" + nameFormatDotExt

// ParsedName is a file name split according to a NameFormat.
type ParsedName struct {
	Stem     string
	Checksum string
	DotExt   string
}

// NameFormat is a compiled checksum-in-name layout, reused across a whole discovery run.
type NameFormat struct {
	raw         string
	re          *regexp.Regexp
	filenameIdx int
	hashIdx     int
	dotExtIdx   int
}

// CompileNameFormat validates format and prepares it for Parse; the returned value is safe to
// reuse across names.
func CompileNameFormat(format string) (NameFormat, error) {
	if err := ValidateNameFormat(format); err != nil {
		return NameFormat{}, err
	}

	re, filenameIdx, hashIdx, dotExtIdx, err := compileNameFormatRegex(format)
	if err != nil {
		return NameFormat{}, err
	}

	return NameFormat{
		raw:         format,
		re:          re,
		filenameIdx: filenameIdx,
		hashIdx:     hashIdx,
		dotExtIdx:   dotExtIdx,
	}, nil
}

// String returns the original layout used to compile f.
func (f NameFormat) String() string {
	return f.raw
}

// Parse matches the whole name against f and reports whether it carries a checksum. Matching
// the template end-to-end keeps the extension capture consistent with Format, including names
// without an extension.
func (f NameFormat) Parse(name string) (ParsedName, bool) {
	if f.re == nil {
		return ParsedName{}, false
	}

	m := f.re.FindStringSubmatch(name)
	if m == nil {
		return ParsedName{}, false
	}

	return ParsedName{
		Stem:     m[f.filenameIdx],
		Checksum: m[f.hashIdx],
		DotExt:   m[f.dotExtIdx],
	}, true
}

// Format expands f with the supplied parts; the layout is assumed to be valid.
func (f NameFormat) Format(stem, checksum, dotExt string) string {
	return strings.NewReplacer(
		nameFormatFilename, stem,
		nameFormatHash, checksum,
		nameFormatDotExt, dotExt,
	).Replace(f.raw)
}

// Apply splits a plain name into stem and extension, then formats it with checksum.
func (f NameFormat) Apply(name, checksum string) string {
	stem, dotExt := SplitName(name)

	return f.Format(stem, checksum, dotExt)
}

// SplitName returns the stem and the extension with its leading dot; a dotfile such as ".hidden"
// is treated as extensionless. It is used when applying a format to a plain name.
func SplitName(name string) (stem, dotExt string) {
	dotExt = filepath.Ext(name)
	if dotExt == name {
		dotExt = ""
	}

	return strings.TrimSuffix(name, dotExt), dotExt
}

// ValidateNameFormat reports whether format can lay out a checksum-bearing name: it must be
// non-empty, contain %FILENAME, %HASH, and %DOTEXT exactly once, place %DOTEXT last, use only
// known placeholders, and avoid path separators and NUL. When %FILENAME precedes %HASH, both
// sides of %HASH must carry a literal separator so hash-shaped text elsewhere in the name
// does not outrank the written checksum during parsing.
func ValidateNameFormat(format string) error {
	if strings.TrimSpace(format) == "" {
		return errors.New("name format is empty")
	}

	if strings.ContainsAny(format, "/\\\x00") {
		return errors.New("name format must not contain path separators or NUL")
	}

	if !strings.HasSuffix(format, nameFormatDotExt) {
		return fmt.Errorf("%s must be the last element", nameFormatDotExt)
	}

	counts := make(map[string]int, 3)
	filenamePos, hashPos, dotExtPos := -1, -1, -1

	for i := 0; i < len(format); i++ {
		if format[i] != '%' {
			continue
		}

		switch {
		case strings.HasPrefix(format[i:], nameFormatFilename):
			counts[nameFormatFilename]++

			if filenamePos < 0 {
				filenamePos = i
			}

			i += len(nameFormatFilename) - 1
		case strings.HasPrefix(format[i:], nameFormatHash):
			counts[nameFormatHash]++

			if hashPos < 0 {
				hashPos = i
			}

			i += len(nameFormatHash) - 1
		case strings.HasPrefix(format[i:], nameFormatDotExt):
			counts[nameFormatDotExt]++

			if dotExtPos < 0 {
				dotExtPos = i
			}

			i += len(nameFormatDotExt) - 1
		default:
			return fmt.Errorf("unknown placeholder at position %d", i)
		}
	}

	for _, token := range []string{nameFormatFilename, nameFormatHash, nameFormatDotExt} {
		if counts[token] != 1 {
			return fmt.Errorf("%s must appear exactly once", token)
		}
	}

	if dotExtPos < filenamePos {
		return fmt.Errorf("%s must follow %s", nameFormatDotExt, nameFormatFilename)
	}

	if filenamePos < hashPos {
		// With an empty separator the hash position floats: the greedy %FILENAME capture
		// lets a hash-shaped extension (e.g. ".deadbeef") win over the checksum written by
		// Apply, so the emitted name would not round-trip and fix/remove would rewrite the
		// wrong region. A leading-%HASH layout is exempt: its hash position is anchored.
		if filenamePos+len(nameFormatFilename) == hashPos {
			return fmt.Errorf("a literal separator is required between %s and %s", nameFormatFilename, nameFormatHash)
		}

		if hashPos+len(nameFormatHash) == dotExtPos {
			return fmt.Errorf("a literal separator is required between %s and %s", nameFormatHash, nameFormatDotExt)
		}
	}

	return nil
}

// compileNameFormatRegex turns the full layout into an anchored regexp with named captures;
// %FILENAME is greedy so the last checksum-shaped text in a prefix wins.
func compileNameFormatRegex(format string) (*regexp.Regexp, int, int, int, error) {
	var b strings.Builder

	b.WriteString("(?s)^")

	for i := 0; i < len(format); {
		switch {
		case strings.HasPrefix(format[i:], nameFormatFilename):
			b.WriteString("(?P<filename>.*)")

			i += len(nameFormatFilename)
		case strings.HasPrefix(format[i:], nameFormatHash):
			b.WriteString("(?P<hash>[0-9a-fA-F]{8})")

			i += len(nameFormatHash)
		case strings.HasPrefix(format[i:], nameFormatDotExt):
			b.WriteString(`(?P<dotext>\.[^.]*)?`)

			i += len(nameFormatDotExt)
		case format[i] == '%':
			return nil, -1, -1, -1, fmt.Errorf("unknown placeholder at position %d", i)
		default:
			j := strings.IndexByte(format[i:], '%')
			if j < 0 {
				j = len(format) - i
			}

			b.WriteString(regexp.QuoteMeta(format[i : i+j]))
			i += j
		}
	}

	b.WriteString("$")

	re, err := regexp.Compile(b.String())
	if err != nil {
		return nil, -1, -1, -1, fmt.Errorf("compile name format: %w", err)
	}

	filenameIdx := re.SubexpIndex("filename")
	hashIdx := re.SubexpIndex("hash")
	dotExtIdx := re.SubexpIndex("dotext")

	if filenameIdx < 0 || hashIdx < 0 || dotExtIdx < 0 {
		return nil, -1, -1, -1, errors.New("name format misses %FILENAME, %HASH, or %DOTEXT")
	}

	return re, filenameIdx, hashIdx, dotExtIdx, nil
}

// ApplyNameFormat compiles format and expands it for name using checksum.
func ApplyNameFormat(format, name, checksum string) (string, error) {
	f, err := CompileNameFormat(format)
	if err != nil {
		return "", err
	}

	return f.Apply(name, checksum), nil
}
