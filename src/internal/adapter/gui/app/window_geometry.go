package app

import (
	"github.com/gotk3/gotk3/gdk"
	"github.com/gotk3/gotk3/gtk"
	"github.com/rs/zerolog/log"

	settings "github.com/ostapkonst/HashVerifier/internal/driver/yamlconfig"
)

// WindowGeometry tracks and persists window size, position, and state across sessions.
type WindowGeometry struct {
	window       *gtk.Window
	settings     *settings.Settings
	windowState  settings.WindowState
	normalWidth  int
	normalHeight int
	normalX      int
	normalY      int
}

// NewWindowGeometry binds a geometry tracker to the given window and settings store for Restore/Save/ConnectEvents.
func NewWindowGeometry(window *gtk.Window, sett *settings.Settings) *WindowGeometry {
	return &WindowGeometry{
		window:      window,
		settings:    sett,
		windowState: settings.WindowStateNormal,
	}
}

// Restore applies the persisted window size, position, and state from settings per WindowSettings.RestoreMode.
func (wg *WindowGeometry) Restore() {
	if wg.settings.Window.RestoreMode == settings.RestoreModeDefault {
		return
	}

	if (wg.settings.Window.RestoreMode == settings.RestoreModeSize ||
		wg.settings.Window.RestoreMode == settings.RestoreModeAll) &&
		(wg.settings.Window.Width > 0 && wg.settings.Window.Height > 0) {
		wg.window.Resize(wg.settings.Window.Width, wg.settings.Window.Height)
		wg.normalWidth = wg.settings.Window.Width
		wg.normalHeight = wg.settings.Window.Height
	}

	if (wg.settings.Window.RestoreMode == settings.RestoreModePosition ||
		wg.settings.Window.RestoreMode == settings.RestoreModeAll) &&
		wg.settings.Window.PositionSaved {
		wg.window.Move(wg.settings.Window.X, wg.settings.Window.Y)
		wg.normalX = wg.settings.Window.X
		wg.normalY = wg.settings.Window.Y
	}

	if wg.settings.Window.RestoreMode == settings.RestoreModeSize ||
		wg.settings.Window.RestoreMode == settings.RestoreModeAll {
		switch wg.settings.Window.WindowState {
		case settings.WindowStateMaximized:
			wg.window.Maximize()
		case settings.WindowStateFullscreen:
			wg.window.Fullscreen()
		}
	}
}

// Save persists the cached window geometry into settings so it survives the next session.
// The cache is kept fresh by configure-event and window-state-event, so no GTK reads happen
// here: on an unmapped window GetPosition would compute the default (centered) position
// instead of the last real one, and non-normal states must keep the prior normal dimensions
// for Restore anyway.
func (wg *WindowGeometry) Save() {
	if wg.settings.Window.RestoreMode == settings.RestoreModeSize ||
		wg.settings.Window.RestoreMode == settings.RestoreModeAll {
		wg.settings.Window.Width = wg.normalWidth
		wg.settings.Window.Height = wg.normalHeight
		state := wg.windowState
		wg.settings.Window.WindowState = state
	}

	if wg.settings.Window.RestoreMode == settings.RestoreModePosition ||
		wg.settings.Window.RestoreMode == settings.RestoreModeAll {
		wg.settings.Window.X = wg.normalX
		wg.settings.Window.Y = wg.normalY
		wg.settings.Window.PositionSaved = true
	}

	if err := wg.settings.AsyncSave(); err != nil {
		log.Error().Err(err).Msg("Failed to save window geometry")
	}
}

// ConnectEvents wires the window-state/configure events to keep the cached normal-state
// geometry fresh; the final capture happens once, in the app shutdown callback.
func (wg *WindowGeometry) ConnectEvents() {
	wg.window.Connect("window-state-event", func(_ *gtk.Window, event *gdk.Event) bool {
		wsEvent := gdk.EventWindowStateNewFromEvent(event)
		if wsEvent == nil {
			return false
		}

		newState := wsEvent.NewWindowState()
		switch {
		case newState&gdk.WINDOW_STATE_FULLSCREEN != 0:
			wg.windowState = settings.WindowStateFullscreen
		case newState&gdk.WINDOW_STATE_MAXIMIZED != 0:
			wg.windowState = settings.WindowStateMaximized
		default:
			wg.windowState = settings.WindowStateNormal
		}

		return false
	})
	wg.window.Connect("configure-event", func(_ *gtk.Window, _ *gdk.Event) bool {
		if wg.windowState == settings.WindowStateNormal {
			width, height := wg.window.GetSize()
			x, y := wg.window.GetPosition()
			wg.normalWidth = width
			wg.normalHeight = height
			wg.normalX = x
			wg.normalY = y
		}

		return false
	})
}
