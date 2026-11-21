package discover

import (
	"context"
	"fmt"
	"os"

	"github.com/ostapkonst/HashVerifier/internal/domain/embedded"
	"github.com/ostapkonst/HashVerifier/internal/domain/result"
	"github.com/ostapkonst/HashVerifier/internal/domain/scan"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// DiscoverConfig is the input for the blocking DiscoverFiles.
type DiscoverConfig struct {
	Sources             []fs.CleanPath
	FollowSymbolicLinks bool
	SkipHidden          bool
	FilesToScan         scan.FilesToScan
	Action              scan.Action
	NameFormat          string
	OnFileDiscovered    func(result result.DiscoverResult)
}

// DiscoverResultStats carries the aggregate counters of a completed DiscoverFiles run.
type DiscoverResultStats struct {
	Stats result.DiscovererStats
}

// ValidateSources rejects any source that cannot be stat-ed; it runs before a run starts so an
// obviously invalid selection never launches a goroutine. An empty list is valid: it means there
// is nothing to scan, and the run completes with zero results.
func ValidateSources(sources []fs.CleanPath) error {
	for _, src := range sources {
		if _, err := os.Stat(src.String()); err != nil {
			// fs.PathError already embeds the op ("stat") and path; another prefix would double them.
			return err
		}
	}

	return nil
}

// resolvePolicies rejects unknown values so a programmatic caller cannot start a run with an
// undefined scope or action; settings-backed callers pass validated values.
func resolvePolicies(filesToScan scan.FilesToScan, action scan.Action) (scan.FilesToScan, scan.Action, error) {
	if !filesToScan.Valid() {
		return "", "", fmt.Errorf("invalid files to scan: %s", filesToScan)
	}

	if !action.Valid() {
		return "", "", fmt.Errorf("invalid action: %s", action)
	}

	return filesToScan, action, nil
}

// resolveNameFormat compiles the configured layout; settings-backed callers pass a validated value.
func resolveNameFormat(raw string) (embedded.NameFormat, error) {
	format, err := embedded.CompileNameFormat(raw)
	if err != nil {
		return embedded.NameFormat{}, fmt.Errorf("invalid name format: %w", err)
	}

	return format, nil
}

// DiscoverFiles is the blocking entry point; it runs the pipeline to completion before returning.
// The returned error carries the run's terminal failure, cancellation included; mismatches and failed
// files are counted in Stats and do not surface as an error.
func DiscoverFiles(ctx context.Context, cfg DiscoverConfig) (DiscoverResultStats, error) {
	if err := ValidateSources(cfg.Sources); err != nil {
		return DiscoverResultStats{}, fmt.Errorf("invalid sources: %w", err)
	}

	filesToScan, action, err := resolvePolicies(cfg.FilesToScan, cfg.Action)
	if err != nil {
		return DiscoverResultStats{}, err
	}

	nameFormat, err := resolveNameFormat(cfg.NameFormat)
	if err != nil {
		return DiscoverResultStats{}, err
	}

	discoverer := NewDiscoverer(ctx, cfg.Sources, cfg.FollowSymbolicLinks, cfg.SkipHidden, filesToScan, action, nameFormat)
	discoverer.Start()

	var hasError error

	for res := range discoverer.Results() {
		if cfg.OnFileDiscovered != nil {
			cfg.OnFileDiscovered(res)
		}

		discoverer.MarkDiscovered(res.Status)
	}

	if err := discoverer.Wait(); err != nil {
		hasError = err
	}

	return DiscoverResultStats{Stats: discoverer.Stats()}, hasError
}
