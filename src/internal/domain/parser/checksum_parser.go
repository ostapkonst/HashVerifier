// Package parser reads SFV and *SUMS checksum files into typed line records.
// Hash-first formats treat lines whose first non-blank character is ';' or '#' as comments.
// SFV recognizes ';' only in the first column, so leading whitespace stays part of the path.
package parser

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/dimchansky/utfbom"

	"github.com/ostapkonst/HashVerifier/internal/domain/algorithm"
	"github.com/ostapkonst/HashVerifier/internal/domain/checksum"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

var (
	hashFirstRe = regexp.MustCompile(`^\s*([a-fA-F0-9]+)\s+\*?(.+)$`)
	sfvRe       = regexp.MustCompile(`^(.+?)\s+([a-fA-F0-9]{8})\s*$`)

	// ErrUnknownFormat is returned when parseLine is asked to parse a format it does not recognize.
	ErrUnknownFormat = errors.New("unknown format")
)

// CheckSumLine is one parsed entry: a checksum path paired with its hex digest.
type CheckSumLine struct {
	RelPath checksum.Path
	Hash    string
}

// ParseCheckSum reads the checksum file and returns its entries. Honors ctx cancellation.
// Returned checksum paths are normalized (backslashes mapped to '/', then filepath.Clean), so a checksum
// file written on Windows resolves on any host.
func ParseCheckSum(ctx context.Context, filename fs.CleanPath, algoType algorithm.Algorithm) (lines []CheckSumLine, err error) {
	select {
	case <-ctx.Done():
		return nil, fmt.Errorf("parse %s: %w", filename.String(), ctx.Err())
	default:
	}

	f, err := os.Open(filename.String())
	if err != nil {
		// fs.PathError already embeds the op ("open") and path; another prefix would double them.
		return nil, err
	}

	defer func() {
		if cerr := f.Close(); cerr != nil {
			err = errors.Join(err, fmt.Errorf("close %s: %w", filename.String(), cerr))
		}
	}()

	lines = make([]CheckSumLine, 0)

	scanner := bufio.NewScanner(utfbom.SkipOnly(f))
	for scanner.Scan() {
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("scan %s: %w", filename.String(), ctx.Err())
		default:
		}

		line := scanner.Text()

		trimmedLine := strings.TrimSpace(line)
		if trimmedLine == "" {
			continue
		}

		format := algorithm.FormatFromAlgorithm(algoType)

		// SFV comments start in the first column: leading whitespace belongs to the path, so
		// " ;file <crc>" is a file rather than a comment. Hash-first formats keep the tolerant
		// check because their path cannot start the line.
		isComment := strings.HasPrefix(trimmedLine, ";")
		if format == algorithm.FormatPathFirst {
			isComment = strings.HasPrefix(line, ";")
		}

		if isComment {
			continue
		}

		if format == algorithm.FormatHashFirst && strings.HasPrefix(trimmedLine, "#") {
			continue
		}

		relPath, hash, err := parseLine(line, algoType)
		if err != nil {
			return nil, fmt.Errorf("parse line %q: %w", line, err)
		}

		lines = append(lines, CheckSumLine{
			RelPath: relPath,
			Hash:    hash,
		})
	}

	if err := scanner.Err(); err != nil {
		// fs.PathError already embeds the op ("read") and path; another prefix would double them.
		return nil, err
	}

	return lines, nil
}

func parseLine(line string, algoType algorithm.Algorithm) (checksum.Path, string, error) {
	format := algorithm.FormatFromAlgorithm(algoType)

	var rawPath, expectedHash string

	switch format {
	case algorithm.FormatHashFirst:
		matches := hashFirstRe.FindStringSubmatch(line)
		if len(matches) != 3 {
			return checksum.Path{}, "", fmt.Errorf("invalid hash-first line: %q", line)
		}

		expectedHash = matches[1]
		rawPath = matches[2]
	case algorithm.FormatPathFirst:
		matches := sfvRe.FindStringSubmatch(line)
		if len(matches) != 3 {
			return checksum.Path{}, "", fmt.Errorf("invalid SFV line: %q", line)
		}

		rawPath = matches[1]
		expectedHash = matches[2]
	default:
		return checksum.Path{}, "", ErrUnknownFormat
	}

	if !algorithm.IsValidHashLength(expectedHash, algoType) {
		return checksum.Path{}, "", fmt.Errorf("invalid hash length %d for %s", len(expectedHash), algoType.String())
	}

	return fixPathSeparator(rawPath), expectedHash, nil
}

func fixPathSeparator(p string) checksum.Path {
	if p == "" {
		return checksum.Path{}
	}

	p = strings.ReplaceAll(p, `\`, "/")

	return checksum.FromTrusted(filepath.Clean(p))
}
