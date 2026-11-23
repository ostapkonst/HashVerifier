// Package discover implements the Discover GUI tab: it opens the sources dialog and runs a
// streaming scan that compares each file's checksum with the one embedded in its name according
// to the configured name format.
package discover

import (
	"context"
	"fmt"

	"github.com/gotk3/gotk3/glib"
	"github.com/gotk3/gotk3/gtk"
	"github.com/inhies/go-bytesize"
	"github.com/rs/zerolog/log"

	"github.com/ostapkonst/HashVerifier/internal/adapter/gui/base"
	"github.com/ostapkonst/HashVerifier/internal/adapter/gui/widgets"
	"github.com/ostapkonst/HashVerifier/internal/domain/result"
	"github.com/ostapkonst/HashVerifier/internal/domain/scan"
	settings "github.com/ostapkonst/HashVerifier/internal/driver/yamlconfig"
	"github.com/ostapkonst/HashVerifier/internal/platform/crash"
	"github.com/ostapkonst/HashVerifier/internal/platform/errs"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
	"github.com/ostapkonst/HashVerifier/internal/platform/reveal"
	"github.com/ostapkonst/HashVerifier/internal/service/discover"
)

// DiscoverTab embeds base.TabBase and holds the sources and scan options.
type DiscoverTab struct {
	*base.TabBase
	treeDiscover        *gtk.TreeView
	listStore           *gtk.ListStore
	contextMenuProvider *widgets.ContextMenuProvider
	progressTracker     *base.ProgressTracker
	labelSuccessV       *gtk.Label
	labelMismatchV      *gtk.Label
	labelFailedV        *gtk.Label
	labelSkippedV       *gtk.Label
	labelPendingV       *gtk.Label
	labelTotalV         *gtk.Label
	labelSpeedV         *gtk.Label

	sources        []widgets.DiscoverSource
	followSymlinks bool
	skipHidden     bool
	filesToScan    scan.FilesToScan
	action         scan.Action
	nameFormat     string
}

// NewDiscoverTab initializes the Discover tab's widgets, restores persisted settings, and connects every handler.
func NewDiscoverTab(ctx context.Context, builder *gtk.Builder, window *gtk.Window, settings *settings.Settings) *DiscoverTab {
	tab := &DiscoverTab{
		TabBase: base.NewTabBase(ctx, builder, window, settings, widgets.NewDiscoverColumnConfig()),
	}
	tab.getWidgets()
	tab.getLabels()
	tab.progressTracker = base.NewProgressTracker(
		tab.Builder,
		"grid_discover_progress",
		"progress_discover_total",
		"progress_discover_curr_file",
		"label_discover_curr_file_value",
	)
	tab.contextMenuProvider = widgets.NewContextMenuProvider(tab.treeDiscover, tab.listStore)
	tab.applySettingsToUI()
	tab.setStartState()
	tab.setupHandlers()

	return tab
}

// sourcePaths returns the paths of every selected source, in list order.
func (t *DiscoverTab) sourcePaths() []fs.CleanPath {
	paths := make([]fs.CleanPath, 0, len(t.sources))

	for _, src := range t.sources {
		paths = append(paths, src.Path)
	}

	return paths
}

// syncRenamedSource retargets an explicit file source after the run renamed it, so the next
// run does not reject the old path as unavailable.
func (t *DiscoverTab) syncRenamedSource(oldPath, newPath fs.CleanPath) {
	key := fs.PathKey(oldPath)

	for i := range t.sources {
		if fs.PathKey(t.sources[i].Path) == key {
			t.sources[i].Path = newPath

			return
		}
	}
}

func (t *DiscoverTab) getWidgets() {
	t.StartButton = widgets.GetButton(t.Builder, "btn_discover_sources")
	t.StopButton = widgets.GetButton(t.Builder, "btn_stop_discover")
	t.treeDiscover = widgets.GetTreeView(t.Builder, "tree_discover")
	t.listStore = widgets.GetListStore(t.Builder, "liststore_discover")
}

func (t *DiscoverTab) getLabels() {
	t.labelSuccessV = widgets.GetLabel(t.Builder, "label_discover_success_value")
	t.labelMismatchV = widgets.GetLabel(t.Builder, "label_discover_mismatch_value")
	t.labelFailedV = widgets.GetLabel(t.Builder, "label_discover_failed_value")
	t.labelSkippedV = widgets.GetLabel(t.Builder, "label_discover_skipped_value")
	t.labelPendingV = widgets.GetLabel(t.Builder, "label_discover_pending_value")
	t.labelTotalV = widgets.GetLabel(t.Builder, "label_discover_total_value")
	t.labelSpeedV = widgets.GetLabel(t.Builder, "label_discover_speed_value")
}

func (t *DiscoverTab) setupHandlers() {
	t.StartButton.Connect("clicked", t.onStart)
	t.StopButton.Connect("clicked", t.CancelOperation)
	t.setupContextMenu()
	t.SetupColumnHandlers(t.treeDiscover, func() {
		if err := t.saveSettings(); err != nil {
			t.LogError("save discover settings", err)
		}
	})
}

func (t *DiscoverTab) onStart() {
	if t.RunActive() {
		return
	}

	dlg := widgets.NewDiscoverSourcesDialog(
		t.Window,
		"Discover Files",
		widgets.DiscoverOptions{
			Sources:             t.sources,
			FollowSymbolicLinks: t.followSymlinks,
			SkipHidden:          t.skipHidden,
			FilesToScan:         t.filesToScan,
			Action:              t.action,
			NameFormat:          t.nameFormat,
		},
		t.Settings.Discover.SourcesDialog.Width,
		t.Settings.Discover.SourcesDialog.Height,
	)
	defer dlg.Destroy()

	options, ok := dlg.Run()

	if ok {
		t.sources = options.Sources
		t.followSymlinks = options.FollowSymbolicLinks
		t.skipHidden = options.SkipHidden
		t.filesToScan = options.FilesToScan
		t.action = options.Action
		t.nameFormat = options.NameFormat

		t.Settings.Discover.SourcesDialog.FollowSymbolicLinks = t.followSymlinks
		t.Settings.Discover.SourcesDialog.SkipHidden = t.skipHidden
		t.Settings.Discover.SourcesDialog.FilesToScan = t.filesToScan
		t.Settings.Discover.SourcesDialog.Action = t.action
		t.Settings.Discover.SourcesDialog.NameFormat = t.nameFormat
	}

	t.saveSourcesDialogSize(dlg)

	if !ok {
		return
	}

	t.runDiscovery()
}

// confirmRenameAction asks before a run whose option combination can rename files; no sources means
// nothing to scan, and combinations that never rename skip the prompt.
func (t *DiscoverTab) confirmRenameAction(sources []fs.CleanPath) bool {
	if len(sources) == 0 || !scan.RenamesFiles(t.action, t.filesToScan) {
		return true
	}

	var message string

	switch t.action {
	case scan.ActionAddMissing:
		message = "Files whose names carry no checksum will be renamed to add one."
	case scan.ActionAddOrFix:
		message = "Files may be renamed to add or correct the checksum embedded in their names."
	case scan.ActionRemove:
		message = "Files will be renamed to remove the checksum embedded in their names."
	default:
		return true
	}

	return widgets.ShowConfirmDialog(t.Window, "Rename Files", message+"\n\nDo you want to continue?")
}

func (t *DiscoverTab) runDiscovery() {
	sources := t.sourcePaths()

	if !t.validateInputs(sources) {
		return
	}

	if !t.confirmRenameAction(sources) {
		return
	}

	followSymlinks := t.followSymlinks
	skipHidden := t.skipHidden
	filesToScan := t.filesToScan
	action := t.action
	nameFormat := t.nameFormat

	lastStats := result.NewDiscovererStats()
	currentIdx := int64(0)

	// Register cancellation on the GTK thread before Stop becomes visible: a click after this
	// point always finds a non-nil Cancel and is never a lost no-op; a possibly pre-canceled
	// ctx makes the worker abort at its first ctx check, like an instant Stop.
	ctx, cancel := context.WithCancel(t.Ctx)
	t.SetCancel(cancel)

	t.activateStopState()

	// Wg.Add(1) immediately after the synchronous validation so a shutdown during the async
	// setup below still waits for the goroutine and never leaks a started RunStream.
	t.Wg.Add(1)

	crash.Go("discoverTab.runDiscovery", func() {
		defer t.Wg.Done()
		defer t.CancelOperation()

		cfg := discover.DiscoverStreamingConfig{
			Sources:             sources,
			FollowSymbolicLinks: followSymlinks,
			SkipHidden:          skipHidden,
			FilesToScan:         filesToScan,
			Action:              action,
			NameFormat:          nameFormat,
		}

		results, err := discover.DiscoverFilesStreaming(ctx, cfg)
		if err != nil {
			widgets.IdleAdd(t.Window, func() {
				t.setStartState()
				widgets.ShowError(t.Window, "Discovery Error", fmt.Sprintf("Failed to start discovery: %v", err))
			})

			return
		}

		log.Info().
			Strs("sources", fs.PathStrings(cfg.Sources)).
			Bool("follow_symbolic_links", cfg.FollowSymbolicLinks).
			Bool("skip_hidden", cfg.SkipHidden).
			Str("files_to_scan", string(cfg.FilesToScan)).
			Str("action", string(cfg.Action)).
			Str("name_format", cfg.NameFormat).
			Msg("Starting discovery")

		appendRows := func(items []discover.DiscoverStreamingResult) {
			// Sync idle: the producer waits for the insert, so the visible table and the
			// counters it reports cannot lag the hashing that has already finished.
			widgets.IdleAddSync(ctx, t.Window, func() {
				// Atomic insert emits a single row-inserted per row instead of Append plus one
				// row-changed per column; vals is reused because the values are copied on insert.
				cols := []int{0, 1, 2, 3, 4, 5, 6, 7, 8, 9}
				vals := make([]interface{}, len(cols))

				for i := range items {
					r := items[i]
					currentIdx += 1

					if !r.Result.RenamedFrom.IsZero() {
						t.syncRenamedSource(r.Result.RenamedFrom, r.Result.Path)
					}

					note := r.Result.Note
					if note != "" {
						note = errs.NormalizeText(note)
					} else if r.Result.Err != nil {
						note = errs.UnwrapAndNormalize(r.Result.Err)
					}

					vals[0] = currentIdx
					vals[1] = r.Result.Path.String()
					vals[2] = bytesize.New(float64(r.Result.ReadBytes)).String()
					vals[3] = r.Result.Status.String()
					vals[4] = r.Result.ActualHash
					vals[5] = r.Result.EmbeddedHash
					vals[6] = note
					vals[7] = r.Result.Status.Color()
					vals[8] = r.Result.ReadBytes
					vals[9] = r.Result.Status.Priority()

					if err := t.listStore.InsertWithValues(nil, -1, cols, vals); err != nil {
						widgets.MustWidget("ListStore", "DiscoverTab.appendRows", err)
					}

					lastStats = r.Stats
				}

				t.updateCounts(lastStats)
			})
		}

		widgets.RunStream(results, widgets.StreamBatchConfig[discover.DiscoverStreamingResult]{
			FlushSize:     widgets.StreamFlushSize,
			FlushInterval: widgets.StreamFlushInterval,
			IsProgress:    func(r discover.DiscoverStreamingResult) bool { return r.IsProgressUpdate },
			GetError:      func(r discover.DiscoverStreamingResult) error { return r.Err },
			OnProgress: func(r discover.DiscoverStreamingResult) {
				stats := r.Stats

				widgets.IdleAddPriority(t.Window, glib.PRIORITY_HIGH_IDLE, func() {
					t.updateLiveStatus(stats)
				})
			},
			OnBatch: appendRows,
			OnFinish: func(hasError error) {
				widgets.IdleAdd(t.Window, func() {
					// Counters are driven by the inserted batches, so lastStats is the final
					// on-screen snapshot when the stream ends.
					stats := lastStats

					if hasError != nil {
						if errs.IsContextDone(hasError) {
							log.Warn().Msg("Discovery canceled")
						} else {
							log.Error().Err(hasError).Msg("Failed to discover files")
							widgets.ShowError(t.Window, "Discovery Error",
								fmt.Sprintf("Failed to discover files: %v", hasError))
						}
					} else {
						log.Info().
							Int("success", stats.Success).
							Int("mismatch", stats.Mismatch).
							Int("failed", stats.Failed).
							Int("skipped", stats.Skipped).
							Int("pending", stats.Pending()).
							Int("total_files", stats.TotalFiles).
							Msg("Discovery stats")
						log.Info().Msg("Discovery completed")
					}

					t.setStartState()

					if hasError == nil && stats.Mismatch+stats.Failed == 0 {
						base.SetFinalLabel(t.labelSuccessV, stats.Success, result.DiscoverSuccess.Color())
					}
				})
			},
		})
	})
}

func (t *DiscoverTab) validateInputs(sources []fs.CleanPath) bool {
	if err := discover.ValidateSources(sources); err != nil {
		widgets.ShowError(t.Window, "Invalid Source Path",
			fmt.Sprintf("Selected sources are unavailable:\n%s", err))

		return false
	}

	return true
}

func (t *DiscoverTab) activateStopState() {
	t.LockRun()

	stats := result.NewDiscovererStats()

	t.listStore.Clear()
	t.updateCounts(stats)
	t.updateLiveStatus(stats)
	t.SuspendSort(t.treeDiscover)
	widgets.ResetColumnWidths(t.treeDiscover)

	t.StartButton.SetVisible(false)
	t.StopButton.SetVisible(true)
	t.progressTracker.ActivateStopState()
}

// setStartState restores the idle state: Discover available and Stop hidden.
func (t *DiscoverTab) setStartState() {
	t.UnlockRun()

	t.StartButton.SetVisible(true)
	t.StopButton.SetVisible(false)
	t.progressTracker.SetStartState()

	t.RestoreSort()
	widgets.ScrollListToTop(t.treeDiscover)
}

// updateCounts renders the counters and aggregate bar from stats taken after a table insert,
// so they never run ahead of the visible rows. updateLiveStatus renders the fields driven by
// producer ticks (speed, current file, per-file bar), which move between inserts.
func (t *DiscoverTab) updateCounts(stats result.DiscovererStats) {
	t.labelSuccessV.SetText(fmt.Sprintf("%d files", stats.Success))
	base.SetStatLabel(t.labelMismatchV, stats.Mismatch, result.DiscoverMismatch.Color())
	base.SetStatLabel(t.labelFailedV, stats.Failed, result.DiscoverFailed.Color())
	base.SetStatLabel(t.labelSkippedV, stats.Skipped, result.DiscoverSkipped.Color())
	t.labelPendingV.SetText(fmt.Sprintf("%d files", stats.Pending()))
	t.labelTotalV.SetText(fmt.Sprintf("%d files", stats.TotalFiles))
	t.progressTracker.UpdateTotalProgress(stats.TotalProgress())
}

func (t *DiscoverTab) updateLiveStatus(stats result.DiscovererStats) {
	t.labelSpeedV.SetText(bytesize.New(stats.Speed).String() + "/s")
	t.progressTracker.UpdateCurrentFile(stats.CurrentFileOrStatus)
	t.progressTracker.UpdateFileProgress(stats.FileHashingProgress)
}

func (t *DiscoverTab) setupContextMenu() {
	columnLabels := []string{"index", "path", "size", "status", "hash", "expected hash", "note"}
	t.contextMenuProvider.CreateMenuWithReveal(1, columnLabels, t.revealSelectedFile)
	t.contextMenuProvider.ConnectRightClick(t.contextMenuProvider.ShowMenu)
}

func (t *DiscoverTab) revealSelectedFile(fullPath fs.CleanPath) {
	crash.Go("discoverTab.revealSelectedFile", func() {
		if err := reveal.Reveal(t.Ctx, fullPath); err != nil {
			widgets.IdleAdd(t.Window, func() {
				widgets.ShowError(t.Window, "Reveal Error",
					fmt.Sprintf("Failed to open file manager:\n%v", err))
			})

			return
		}
	})
}

func (t *DiscoverTab) applySettingsToUI() {
	t.ColumnConfig.ApplyColumnOrder(t.treeDiscover, t.Settings.Discover.ColumnOrder)
	t.ApplySortOrder(t.treeDiscover, t.Settings.Discover.SortColumn, t.Settings.Discover.SortOrder)

	t.followSymlinks = t.Settings.Discover.SourcesDialog.FollowSymbolicLinks
	t.skipHidden = t.Settings.Discover.SourcesDialog.SkipHidden
	t.filesToScan = t.Settings.Discover.SourcesDialog.FilesToScan
	t.action = t.Settings.Discover.SourcesDialog.Action
	t.nameFormat = t.Settings.Discover.SourcesDialog.NameFormat
}

func (t *DiscoverTab) saveSettings() error {
	if !widgets.IsAlive(t.Window) {
		return nil
	}

	t.Settings.Discover.ColumnOrder = t.ColumnConfig.GetColumnOrder(t.treeDiscover)

	// While a bulk run has sorting suspended the indicators are hidden, so GetSortState would
	// report "" and overwrite the persisted column; keep the saved value in that window.
	if !t.SortSuspended() {
		sortColumn, sortOrder := t.ColumnConfig.GetSortState(t.treeDiscover)

		t.Settings.Discover.SortColumn = sortColumn
		if sortOrder == gtk.SORT_DESCENDING {
			t.Settings.Discover.SortOrder = settings.SortOrderDesc
		} else {
			t.Settings.Discover.SortOrder = settings.SortOrderAsc
		}
	}

	return t.Settings.AsyncSave()
}

func (t *DiscoverTab) saveSourcesDialogSize(dlg *widgets.DiscoverSourcesDialog) {
	w, h := dlg.GetSize()
	t.Settings.Discover.SourcesDialog.Width = w
	t.Settings.Discover.SourcesDialog.Height = h

	if err := t.Settings.AsyncSave(); err != nil {
		t.LogError("save discover sources dialog size", err)
	}
}
