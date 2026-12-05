// Package app is the GTK3 lifecycle layer: it initializes the main window and wires the tabs.
package app

import (
	"context"
	"fmt"
	"runtime"

	"github.com/gotk3/gotk3/gdk"
	"github.com/gotk3/gotk3/glib"
	"github.com/gotk3/gotk3/gtk"
	"github.com/rs/zerolog/log"

	"github.com/ostapkonst/HashVerifier/internal/adapter/cli/base"
	guibase "github.com/ostapkonst/HashVerifier/internal/adapter/gui/base"
	"github.com/ostapkonst/HashVerifier/internal/adapter/gui/discover"
	"github.com/ostapkonst/HashVerifier/internal/adapter/gui/generate"
	"github.com/ostapkonst/HashVerifier/internal/adapter/gui/hash"
	"github.com/ostapkonst/HashVerifier/internal/adapter/gui/verify"
	"github.com/ostapkonst/HashVerifier/internal/adapter/gui/widgets"
	"github.com/ostapkonst/HashVerifier/internal/domain/algorithm"
	settings "github.com/ostapkonst/HashVerifier/internal/driver/yamlconfig"
	"github.com/ostapkonst/HashVerifier/internal/platform/crash"
	"github.com/ostapkonst/HashVerifier/internal/platform/flatpak"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
	"github.com/ostapkonst/HashVerifier/internal/platform/opendocs"
	"github.com/ostapkonst/HashVerifier/internal/platform/shutdown"
)

// App is the GTK application: top-level window, four tabs, and the lifecycle helpers
// (drag-drop, tab manager, window geometry, path resolver).
type App struct {
	window       *gtk.Window
	builder      *gtk.Builder
	generateTab  *generate.GenerateTab
	verifyTab    *verify.VerifyTab
	hashTab      *hash.HashTab
	discoverTab  *discover.DiscoverTab
	icon         *gdk.Pixbuf
	ctx          context.Context
	settings     *settings.Settings
	notebook     *gtk.Notebook
	tabManager   *TabManager
	windowGeom   *WindowGeometry
	pathResolver *PathResolver
	dragAndDrop  *DragAndDrop
	runGate      *guibase.RunGate
	noConfig     bool
}

// Run starts GTK, builds the window, and blocks until shutdown.
//
// path is the literal string passed by the CLI dispatcher (root-level, any 0–1 command-line args).
// It is intended to be a file or directory to autofill, but the dispatcher does no flag parsing, so
// any user-supplied string reaches this function — flags like "--version" or names that happen to
// match a CLI command name (e.g. "generate") all land here. PathResolver rejects unstatable values
// and the GUI opens normally without autofill.
//
// noConfig enables ephemeral mode (settings are neither read nor written). Callers are expected to
// resolve noConfig against the env themselves (env.NoConfig) before calling Run.
func Run(path string, noConfig bool) error {
	errc := make(chan error, 1)

	// gtk.Main must own the calling thread: GUI calls must happen on the thread that called
	// gtk.Init, and on macOS AppKit dispatches document-open and quit callbacks on the main
	// thread's run loop. Panics reach main's deferred crash.Recover.
	runtime.LockOSThread()

	gtk.Init(nil)
	installFinalizerStrategy()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	app := &App{ctx: ctx, noConfig: noConfig}
	if err := app.initUI(); err != nil {
		return fmt.Errorf("failed to initialize UI: %w", err)
	}

	// A modal dialog centers on its transient parent, so the Flatpak warning has to wait
	// until the window manager has placed the main window. Connecting before Show keeps the
	// first map-event from being missed; the idle then runs after pending configure events,
	// when the parent has its final geometry. The startup autofill shares the idle so it
	// stays ordered after the warning, as it was before the warning moved off the init path.
	var mapHandle glib.SignalHandle

	mapHandle = app.window.Connect("map-event", func(_ *gtk.Window, _ *gdk.Event) bool {
		app.window.HandlerDisconnect(mapHandle)
		widgets.IdleAdd(app.window, func() {
			app.showFlatpakWarningIfNeeded()
			app.fillTabAndSwitchRaw(path)
		})

		return false
	})

	app.window.Show()

	// Open-document callbacks (double-click, "Open With", Dock drops) are dispatched by
	// AppKit on the main thread's run loop; Install before gtk.Main so startup opens land.
	opendocs.Install(func(p fs.CleanPath) {
		widgets.IdleAdd(app.window, func() {
			app.fillTabAndSwitch(p)
			// macOS activates the app on an open-document event but does not restore a
			// minimized window; Present deiconifies and raises it.
			app.window.Present()
		})
	})

	shutdown.AddCallback(func() error {
		cancel()
		app.generateTab.Wait()
		app.verifyTab.Wait()
		app.hashTab.Wait()
		app.discoverTab.Wait()
		// Every close path funnels here with the window still alive (delete-event only
		// hides it and triggers shutdown; signals and macOS AppKit quit arrive directly),
		// so the geometry is captured exactly once, here, on the GTK thread. The idle
		// skips Save only if the window was destroyed externally. app.ctx is canceled
		// above, so the wait must not use it; a blocked GTK loop is still bounded by
		// Wait's timeout.
		widgets.IdleAddSync(context.Background(), app.window, app.windowGeom.Save)
		// Drain any pending AsyncSave so the last user-driven change lands on disk
		// before gtk_main quits; writeMu serializes against Sync Save() from CLI hooks.
		app.settings.Close()

		return nil
	})

	// The GTK loop must stop in every outcome: after a normal drain, and also when Wait
	// returns on timeout or a second signal while callbacks may still be running.
	// IdleAdd is thread-safe; posting from this goroutine keeps the process from
	// lingering windowless when a callback hangs. Starting Wait after AddCallback
	// guarantees the callbacks are registered.
	go func() {
		defer crash.Recover()()

		err := shutdown.Wait()

		glib.IdleAdd(gtk.MainQuit)

		errc <- err
	}()

	gtk.Main()

	return base.MapShutdownError(<-errc)
}

// installFinalizerStrategy reaps gotk3 finalizers on the GTK thread in bounded batches, so the
// runtime finalizer goroutine cannot free native objects while GTK is using them. All gotk3
// object access must stay on this thread for that guarantee to hold.
func installFinalizerStrategy() {
	const (
		finalizerQueueCapacity = 1024
		finalizerPollMillis    = 50
		finalizerBatchSize     = 256
	)

	finalizers := make(chan glib.Finalizer, finalizerQueueCapacity)

	glib.FinalizerStrategy = func(f glib.Finalizer) {
		finalizers <- f
	}

	glib.TimeoutAdd(finalizerPollMillis, func() bool {
		for range finalizerBatchSize {
			select {
			case f := <-finalizers:
				f()
			default:
				return true
			}
		}

		return true
	})
}

func (a *App) fillTabAndSwitchRaw(path string) {
	if a.runGate.IsLocked() {
		return
	}

	pathType, resolvedPath, err := a.pathResolver.Resolve(path)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to fill tab because of invalid path")
		return
	}

	a.applyPath(pathType, resolvedPath)
}

func (a *App) fillTabAndSwitch(path fs.CleanPath) {
	if a.runGate.IsLocked() {
		return
	}

	pathType, err := a.pathResolver.ResolvePath(path)
	if err != nil {
		log.Warn().Err(err).Msg("Failed to fill tab because of invalid path")
		return
	}

	a.applyPath(pathType, path)
}

func (a *App) applyPath(pathType PathType, path fs.CleanPath) {
	switch pathType {
	case PathTypeDirectory:
		if err := a.generateTab.Fill(path); err != nil {
			log.Warn().Err(err).Str("path", path.String()).Msg("Failed to fill Generate tab")
		}

		a.tabManager.ApplySelectedPage(a.tabManager.GetTabNumberByName("generate"))
		a.generateTab.FocusMainAction()
	case PathTypeFile:
		if _, err := algorithm.ResolveAlgorithmFromFile(path.String()); err == nil {
			if err := a.verifyTab.Fill(path); err != nil {
				log.Warn().Err(err).Str("path", path.String()).Msg("Failed to fill Verify tab")
			}

			a.tabManager.ApplySelectedPage(a.tabManager.GetTabNumberByName("verify"))
			a.verifyTab.FocusMainAction()
		} else {
			if err := a.hashTab.Fill(path); err != nil {
				log.Warn().Err(err).Str("path", path.String()).Msg("Failed to fill Hash tab")
			}

			a.tabManager.ApplySelectedPage(a.tabManager.GetTabNumberByName("hash"))
			a.hashTab.FocusMainAction()
		}
	}
}

func (a *App) initUI() error {
	noConfig := a.noConfig

	builder, err := widgets.GetMainForm()
	if err != nil {
		return fmt.Errorf("failed to get main form: %w", err)
	}

	a.builder = builder

	favIcon, err := widgets.GetMainIcon()
	if err != nil {
		return fmt.Errorf("failed to get main icon: %w", err)
	}

	a.icon = favIcon

	window, err := widgets.GetMainWindow(builder)
	if err != nil {
		return fmt.Errorf("failed to get main window: %w", err)
	}

	a.window = window
	if noConfig {
		window.SetTitle("HashVerifier — Ephemeral Mode")
	}

	window.SetIcon(favIcon)
	window.Connect("delete-event", func(_ *gtk.Window, _ *gdk.Event) bool {
		// Delegate closing to the unified shutdown path instead of letting GTK destroy
		// the window: shutdown captures the geometry and needs a live window for that.
		// Hiding gives immediate visual feedback while operations drain.
		window.Hide()
		shutdown.GracefulShutdown()

		return true
	})
	window.Connect("destroy", func() {
		shutdown.GracefulShutdown()
	})

	a.connectAboutButton()

	if noConfig {
		a.settings = settings.NewDefaultsWithWorker(true)
	} else {
		a.settings, err = settings.Load()
		if err != nil {
			log.Warn().Err(err).Msg("Failed to load settings, using defaults")

			a.settings = settings.NewDefaultsWithWorker(false)
		}
	}

	for _, w := range a.settings.LoadWarnings() {
		log.Warn().
			Str("field", w.Field).
			Str("invalid_value", w.Value).
			Str("default", w.Default).
			Msg("Invalid settings value, replaced with default")
	}

	a.runGate = guibase.NewRunGate()

	a.generateTab = generate.NewGenerateTab(a.ctx, a.builder, a.window, a.settings)
	a.verifyTab = verify.NewVerifyTab(a.ctx, a.builder, a.window, a.settings)
	a.hashTab = hash.NewHashTab(a.ctx, a.builder, a.window, a.settings)
	a.discoverTab = discover.NewDiscoverTab(a.ctx, a.builder, a.window, a.settings)

	a.generateTab.SetRunGate(a.runGate, "generate")
	a.verifyTab.SetRunGate(a.runGate, "verify")
	a.hashTab.SetRunGate(a.runGate, "hash")
	a.discoverTab.SetRunGate(a.runGate, "discover")

	a.notebook = widgets.GetNotebook(a.builder, "notebook")
	a.tabManager = NewTabManager(a.notebook, a.window, a.settings)
	a.windowGeom = NewWindowGeometry(a.window, a.settings)
	a.pathResolver = NewPathResolver()
	a.dragAndDrop = NewDragAndDrop(a.window, func(path fs.CleanPath) {
		a.fillTabAndSwitch(path)
	})

	a.runGate.OnChange = func(locked bool) {
		a.generateTab.SetStartEnabled(!locked)
		a.verifyTab.SetStartEnabled(!locked)
		a.hashTab.SetStartEnabled(!locked)
		a.discoverTab.SetStartEnabled(!locked)
		a.dragAndDrop.SetEnabled(!locked)
	}

	a.tabManager.ApplyTabOrder()
	a.tabManager.ApplyCurrentPage()
	a.windowGeom.Restore()
	a.tabManager.ConnectReorderHandler()
	a.tabManager.ConnectSwitchHandler()
	a.windowGeom.ConnectEvents()
	a.dragAndDrop.Setup()
	a.dragAndDrop.DisableDropOnInputWidgets(a.window)

	return nil
}

func (a *App) connectAboutButton() {
	aboutBtn := widgets.GetButton(a.builder, "main_about")

	aboutBtn.Connect("clicked", func() {
		widgets.ShowAboutDialog(a.window, a.icon)
	})
}

func (a *App) showFlatpakWarningIfNeeded() {
	if a.settings.Flatpak.SuppressSandboxWarning {
		return
	}

	if !flatpak.IsRunningInFlatpak() {
		return
	}

	if flatpak.HasFullHostAccess() {
		return
	}

	suppress := widgets.ShowFlatpakSandboxWarningDialog(a.window)
	if !suppress {
		return
	}

	a.settings.Flatpak.SuppressSandboxWarning = true
	if err := a.settings.AsyncSave(); err != nil {
		log.Error().Err(err).Msg("Failed to save Flatpak warning suppression setting")
	}
}
