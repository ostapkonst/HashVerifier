// Package result defines status enums, per-file result records, and progress statistics
// shared by the generator, verifier, and discoverer services.
package result

import (
	"time"

	"github.com/ostapkonst/HashVerifier/internal/domain/checksum"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// ProgressUpdateInterval is how often the streaming services publish a progress update.
// 50ms keeps the live counters smooth without flooding the GTK main loop with idle callbacks.
const ProgressUpdateInterval = 50 * time.Millisecond

// VerifyResult is one file's verify outcome — emitted as the verifier streams so the
// GUI can render rows as they complete. Path is the checksum-file path; FullPath is the
// resolved host path.
type VerifyResult struct {
	Path         checksum.Path
	FullPath     fs.CleanPath
	ActualHash   string
	ExpectedHash string
	Status       VerifyStatusType
	ReadBytes    int64
	Err          error
}

// GenerateResult is one file's generate outcome — emitted as the generator streams so the
// GUI can render rows as they complete. RelPath is the checksum-file path; FullPath is the
// resolved host path. Note carries raw informational text (the skip reason), while Err
// carries a failure only.
type GenerateResult struct {
	RelPath   checksum.Path
	FullPath  fs.CleanPath
	Hash      string
	ReadBytes int64
	Err       error
	Status    GenerateStatusType
	Note      string
}

// DiscoverResult is one file's discover outcome — emitted as the discoverer streams so the
// GUI can render rows as they complete. Path is the absolute path shown to the user, and
// RenamedFrom holds the pre-rename path when the run renamed the file (empty otherwise).
// Note carries raw informational text (skip reason or action result), while Err carries a
// failure only.
type DiscoverResult struct {
	Path         fs.CleanPath
	RenamedFrom  fs.CleanPath
	ActualHash   string
	EmbeddedHash string
	Status       DiscoverStatusType
	ReadBytes    int64
	Err          error
	Note         string
}

// GeneratorStats is the rolling snapshot of a generate run used by the GUI to render
// progress, throughput, and the latest file.
type GeneratorStats struct {
	TotalFiles          int
	Processed           int
	WithErrors          int
	Skipped             int
	CurrentFileOrStatus string
	FileHashingProgress float64
	Speed               float64
}

// NewGeneratorStats returns stats initialized with a "ready" placeholder.
func NewGeneratorStats() GeneratorStats {
	return GeneratorStats{
		CurrentFileOrStatus: StatusReady,
	}
}

// Pending is derived as TotalFiles minus every terminal counter so the GUI can show
// "files remaining" without an extra field.
func (g GeneratorStats) Pending() int {
	return g.TotalFiles - g.Processed - g.WithErrors - g.Skipped
}

// TotalProgress returns 0..1 fraction of files no longer pending.
func (g GeneratorStats) TotalProgress() float64 {
	if g.TotalFiles == 0 {
		return 0
	}

	return float64(g.TotalFiles-g.Pending()) / float64(g.TotalFiles)
}

// VerifierStats is the rolling snapshot of a verify run used by the GUI to render
// progress, throughput, and the latest file.
type VerifierStats struct {
	TotalFiles          int
	Matched             int
	Mismatch            int
	Unreadable          int
	CurrentFileOrStatus string
	FileHashingProgress float64
	Speed               float64
}

// NewVerifierStats returns stats initialized with a "ready" placeholder.
func NewVerifierStats() VerifierStats {
	return VerifierStats{
		CurrentFileOrStatus: StatusReady,
	}
}

// Pending is derived as TotalFiles minus every terminal counter so the GUI can show
// "files remaining" without an extra field.
func (v VerifierStats) Pending() int { return v.TotalFiles - v.Matched - v.Mismatch - v.Unreadable }

// TotalProgress returns 0..1 fraction of files no longer pending.
func (v VerifierStats) TotalProgress() float64 {
	if v.TotalFiles == 0 {
		return 0
	}

	return float64(v.TotalFiles-v.Pending()) / float64(v.TotalFiles)
}

// DiscovererStats is the rolling snapshot of a discover run used by the GUI to render
// progress, throughput, and the latest file.
type DiscovererStats struct {
	TotalFiles          int
	Success             int
	Mismatch            int
	Failed              int
	Skipped             int
	CurrentFileOrStatus string
	FileHashingProgress float64
	Speed               float64
}

// NewDiscovererStats returns stats initialized with a "ready" placeholder.
func NewDiscovererStats() DiscovererStats {
	return DiscovererStats{
		CurrentFileOrStatus: StatusReady,
	}
}

// Pending is derived as TotalFiles minus every terminal counter so the GUI can show
// "files remaining" without an extra field.
func (d DiscovererStats) Pending() int {
	return d.TotalFiles - d.Success - d.Mismatch - d.Failed - d.Skipped
}

// TotalProgress returns 0..1 fraction of files no longer pending.
func (d DiscovererStats) TotalProgress() float64 {
	if d.TotalFiles == 0 {
		return 0
	}

	return float64(d.TotalFiles-d.Pending()) / float64(d.TotalFiles)
}
