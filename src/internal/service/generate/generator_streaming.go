package generate

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/ostapkonst/HashVerifier/internal/appmeta"
	"github.com/ostapkonst/HashVerifier/internal/domain/algorithm"
	"github.com/ostapkonst/HashVerifier/internal/domain/checksum"
	"github.com/ostapkonst/HashVerifier/internal/domain/exclude"
	"github.com/ostapkonst/HashVerifier/internal/domain/result"
	"github.com/ostapkonst/HashVerifier/internal/domain/walk"
	"github.com/ostapkonst/HashVerifier/internal/platform/crash"
	"github.com/ostapkonst/HashVerifier/internal/platform/eol"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// GenerateStreamingResult is one streaming item: a per-file result, a progress tick, or a terminal error.
// IsProgressUpdate marks the stats-only snapshots, including the final success tick. Err is non-nil
// only on the terminal failure item; completion itself is signaled by the channel closing.
type GenerateStreamingResult struct {
	Result           result.GenerateResult
	Stats            result.GeneratorStats
	Err              error
	IsProgressUpdate bool
}

// GenerateStreamingConfig feeds the streaming variant; OnFileHashed is absent because
// consumers subscribe via the channel.
type GenerateStreamingConfig struct {
	InputDir            fs.CleanPath
	OutputFile          fs.CleanPath
	Algorithm           algorithm.Algorithm
	DirPrefix           checksum.Path
	FollowSymbolicLinks bool
	SortPaths           bool
	SkipHidden          bool
	ExcludeMatcher      *exclude.Matcher
}

// GenerateChecksumsStreamingToFile returns a channel of progress events; close of the channel signals
// completion. It creates and truncates cfg.OutputFile before returning, so the caller must have
// obtained the overwrite consent. The returned error covers start-up failures only; the run's
// terminal error, cancellation included, arrives in Err on the last item before the channel closes.
func GenerateChecksumsStreamingToFile(ctx context.Context, cfg GenerateStreamingConfig) (<-chan GenerateStreamingResult, error) {
	if err := ValidateInputDir(cfg.InputDir); err != nil {
		return nil, fmt.Errorf("invalid input dir: %w", err)
	}

	if err := ValidateOutputFile(cfg.OutputFile); err != nil {
		return nil, fmt.Errorf("invalid output file: %w", err)
	}

	if cfg.Algorithm == algorithm.Unknown {
		return nil, algorithm.ErrAlgorithmNotSpecified
	}

	f, err := os.Create(cfg.OutputFile.String())
	if err != nil {
		return nil, fmt.Errorf("failed to create checksum file: %w", err)
	}

	bw := bufio.NewWriter(f)
	if _, err := bw.WriteString(appmeta.GetChecksumHeader()); err != nil {
		hasError := fmt.Errorf("failed to write program header: %w", err)
		if cerr := f.Close(); cerr != nil {
			hasError = errors.Join(hasError, fmt.Errorf("close checksum file: %w", cerr))
		}

		return nil, hasError
	}

	resultCh := make(chan GenerateStreamingResult, 1)

	crash.Go("generate.streaming.consumer", func() {
		var hasError error

		defer close(resultCh)

		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		generator := NewGeneratorWithExclusions(
			ctx, cfg.InputDir, cfg.OutputFile, cfg.Algorithm, cfg.DirPrefix,
			cfg.FollowSymbolicLinks, cfg.SortPaths,
			cfg.SkipHidden,
			cfg.ExcludeMatcher,
		)
		generator.Start()

		done := make(chan struct{})

		crash.Go("generate.streaming.progressTicker", func() {
			defer close(done)

			sendStats := func() bool {
				select {
				case resultCh <- GenerateStreamingResult{
					Stats:            generator.Stats(),
					IsProgressUpdate: true,
				}:
					return true
				case <-ctx.Done():
					return false
				}
			}

			// Immediate snapshot so the UI shows progress without waiting one interval.
			if !sendStats() {
				return
			}

			ticker := time.NewTicker(result.ProgressUpdateInterval)
			defer ticker.Stop()

			for {
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
					if !sendStats() {
						return
					}
				}
			}
		})

		for res := range generator.Results() {
			if res.Status != result.GenSkipped {
				line := walk.FormatLine(res.RelPath, res.Hash, cfg.Algorithm)

				if _, err := bw.WriteString(line + eol.PlatformEOL); err != nil {
					hasError = fmt.Errorf("failed to write line: %w", err)
					break
				}
			}

			generator.MarkGenerated(res.Status)

			resultCh <- GenerateStreamingResult{
				Result: res,
				Stats:  generator.Stats(),
			}
		}

		cancel()

		if err := generator.Wait(); err != nil {
			hasError = errors.Join(hasError, err)
		}

		<-done

		if _, err := bw.WriteString(formatStatsFooter(generator.Stats(), hasError)); err != nil {
			hasError = errors.Join(hasError, fmt.Errorf("failed to write stats footer: %w", err))
		}

		if err := bw.Flush(); err != nil {
			hasError = errors.Join(hasError, fmt.Errorf("failed to flush buffer: %w", err))
		}

		if cerr := f.Close(); cerr != nil {
			hasError = errors.Join(hasError, fmt.Errorf("close checksum file: %w", cerr))
		}

		resultCh <- GenerateStreamingResult{
			Stats:            generator.Stats(),
			IsProgressUpdate: true,
			Err:              hasError,
		}
	})

	return resultCh, nil
}
