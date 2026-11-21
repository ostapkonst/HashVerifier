package discover

import (
	"context"
	"fmt"
	"time"

	"github.com/ostapkonst/HashVerifier/internal/domain/result"
	"github.com/ostapkonst/HashVerifier/internal/domain/scan"
	"github.com/ostapkonst/HashVerifier/internal/platform/crash"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// DiscoverStreamingResult is one streaming item: a per-file result, a progress tick, or a terminal error.
// IsProgressUpdate marks the stats-only snapshots, including the final success tick. Err is non-nil
// only on the terminal failure item; completion itself is signaled by the channel closing.
type DiscoverStreamingResult struct {
	Result           result.DiscoverResult
	Stats            result.DiscovererStats
	Err              error
	IsProgressUpdate bool
}

// DiscoverStreamingConfig feeds the streaming variant; OnFileDiscovered is absent because
// consumers subscribe via the channel.
type DiscoverStreamingConfig struct {
	Sources             []fs.CleanPath
	FollowSymbolicLinks bool
	SkipHidden          bool
	FilesToScan         scan.FilesToScan
	Action              scan.Action
	NameFormat          string
}

// DiscoverFilesStreaming returns a channel of progress events; close of the channel signals completion.
// The returned error covers start-up failures only; the run's terminal error, cancellation
// included, arrives in Err on the last item before the channel closes.
func DiscoverFilesStreaming(ctx context.Context, cfg DiscoverStreamingConfig) (<-chan DiscoverStreamingResult, error) {
	if err := ValidateSources(cfg.Sources); err != nil {
		return nil, fmt.Errorf("invalid sources: %w", err)
	}

	filesToScan, action, err := resolvePolicies(cfg.FilesToScan, cfg.Action)
	if err != nil {
		return nil, err
	}

	nameFormat, err := resolveNameFormat(cfg.NameFormat)
	if err != nil {
		return nil, err
	}

	resultCh := make(chan DiscoverStreamingResult, 1)

	crash.Go("discover.streaming.consumer", func() {
		defer close(resultCh)

		ctx, cancel := context.WithCancel(ctx)
		defer cancel()

		discoverer := NewDiscoverer(ctx, cfg.Sources, cfg.FollowSymbolicLinks, cfg.SkipHidden, filesToScan, action, nameFormat)
		discoverer.Start()

		var hasError error

		done := make(chan struct{})

		crash.Go("discover.streaming.progressTicker", func() {
			defer close(done)

			sendStats := func() bool {
				select {
				case resultCh <- DiscoverStreamingResult{
					Stats:            discoverer.Stats(),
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

		for res := range discoverer.Results() {
			discoverer.MarkDiscovered(res.Status)

			resultCh <- DiscoverStreamingResult{
				Result: res,
				Stats:  discoverer.Stats(),
			}
		}

		cancel()

		if err := discoverer.Wait(); err != nil {
			hasError = err
		}

		<-done

		resultCh <- DiscoverStreamingResult{
			Stats:            discoverer.Stats(),
			IsProgressUpdate: true,
			Err:              hasError,
		}
	})

	return resultCh, nil
}
