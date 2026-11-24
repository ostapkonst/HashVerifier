// Package hash contains the use-case orchestration for hashing a single file with one or more algorithms.
// The blocking and streaming entry points validate in the same order: the source file, then the
// algorithm set.
package hash

import (
	"context"
	"errors"
	"fmt"
	"os"

	"github.com/ostapkonst/HashVerifier/internal/domain/algorithm"
	"github.com/ostapkonst/HashVerifier/internal/domain/hashfn"
	"github.com/ostapkonst/HashVerifier/internal/domain/result"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// HashConfig holds the file path and algorithm set hashed in one pass; HashFile and HashFileStreaming
// share it because the operation has no per-file callback.
type HashConfig struct {
	FilePath   fs.CleanPath
	Algorithms []algorithm.Algorithm
}

// HashResult groups the digests returned by HashFile, keyed by algorithm.
type HashResult struct {
	Hashes map[algorithm.Algorithm]string
}

// ErrNoAlgorithms is returned when HashConfig carries no algorithms to hash with.
var ErrNoAlgorithms = errors.New("no algorithms specified")

// ValidateFilePath rejects paths that do not exist or are not regular files, before the read begins; a FIFO
// input would block the calculator's open read forever, so it is refused up front.
func ValidateFilePath(path fs.CleanPath) error {
	fileInfo, err := os.Stat(path.String())
	if err != nil {
		// fs.PathError already embeds the op ("stat") and path; another prefix would double them.
		return err
	}

	if fileInfo.IsDir() {
		return fmt.Errorf("path is a directory: %s", path.String())
	}

	if !fileInfo.Mode().IsRegular() {
		return fmt.Errorf("path is not a regular file: %s", path.String())
	}

	return nil
}

// HashFile is the blocking entry point; it computes all cfg.Algorithms on cfg.FilePath in a single
// read pass. The returned error carries the run's terminal failure, cancellation included; an empty
// algorithm set returns ErrNoAlgorithms.
func HashFile(ctx context.Context, cfg HashConfig) (HashResult, error) {
	if err := ValidateFilePath(cfg.FilePath); err != nil {
		return HashResult{}, fmt.Errorf("invalid file path: %w", err)
	}

	if len(cfg.Algorithms) == 0 {
		return HashResult{}, ErrNoAlgorithms
	}

	speedTracker := result.NewSpeedTracker()
	hashCalc := hashfn.NewMultiHashCalculator(cfg.FilePath, cfg.Algorithms, speedTracker)

	multiResult, err := hashCalc.Calculate(ctx)
	if err != nil {
		return HashResult{}, err
	}

	return HashResult{
		Hashes: multiResult.Hashes,
	}, nil
}
