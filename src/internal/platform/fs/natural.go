package fs

import (
	"path/filepath"
	"strings"
)

// NaturalCompare compares strings case-sensitively, treating ASCII digit runs as numbers so
// "file2" sorts before "file10"; equal natural sequences fall back to lexical order.
func NaturalCompare(a, b string) int {
	if a == b {
		return 0
	}

	i, j := 0, 0

	for i < len(a) && j < len(b) {
		if isASCIIDigit(a[i]) && isASCIIDigit(b[j]) {
			aEnd := scanDigits(a, i)
			bEnd := scanDigits(b, j)

			if cmp := compareDigitRuns(a[i:aEnd], b[j:bEnd]); cmp != 0 {
				return cmp
			}

			i, j = aEnd, bEnd

			continue
		}

		if a[i] != b[j] {
			if a[i] < b[j] {
				return -1
			}

			return 1
		}

		i++
		j++
	}

	switch {
	case i < len(a):
		return 1
	case j < len(b):
		return -1
	default:
		return strings.Compare(a, b)
	}
}

// NaturalPathCompare compares paths component by component with NaturalCompare, so a directory
// and its contents sort before a sibling whose name merely continues the directory name.
func NaturalPathCompare(a, b string) int {
	separator := string(filepath.Separator)
	aParts := strings.Split(filepath.Clean(a), separator)
	bParts := strings.Split(filepath.Clean(b), separator)
	limit := min(len(aParts), len(bParts))

	for i := 0; i < limit; i++ {
		if cmp := NaturalCompare(aParts[i], bParts[i]); cmp != 0 {
			return cmp
		}
	}

	switch {
	case len(aParts) < len(bParts):
		return -1
	case len(aParts) > len(bParts):
		return 1
	default:
		return 0
	}
}

func isASCIIDigit(c byte) bool {
	return c >= '0' && c <= '9'
}

func scanDigits(s string, start int) int {
	for start < len(s) && isASCIIDigit(s[start]) {
		start++
	}

	return start
}

func compareDigitRuns(a, b string) int {
	a = strings.TrimLeft(a, "0")
	b = strings.TrimLeft(b, "0")

	switch {
	case len(a) < len(b):
		return -1
	case len(a) > len(b):
		return 1
	default:
		return strings.Compare(a, b)
	}
}
