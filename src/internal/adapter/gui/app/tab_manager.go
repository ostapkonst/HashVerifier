package app

import (
	"github.com/gotk3/gotk3/gtk"
	"github.com/rs/zerolog/log"

	"github.com/ostapkonst/HashVerifier/internal/adapter/gui/widgets"
	settings "github.com/ostapkonst/HashVerifier/internal/driver/yamlconfig"
)

// TabManager owns notebook tab reordering and current-page persistence around settings.Window.TabOrder and CurrentPage.
type TabManager struct {
	notebook *gtk.Notebook
	window   *gtk.Window
	settings *settings.Settings
}

// NewTabManager wires a TabManager to its notebook, parent window, and settings store.
func NewTabManager(notebook *gtk.Notebook, window *gtk.Window, settings *settings.Settings) *TabManager {
	return &TabManager{
		notebook: notebook,
		window:   window,
		settings: settings,
	}
}

// GetTabOrder lists every notebook page by its widget name in current visual order;
// nameless or non-Box pages are skipped.
func (tm *TabManager) GetTabOrder() []string {
	var order []string

	nPages := tm.notebook.GetNPages()
	for i := range nPages {
		child, err := tm.notebook.GetNthPage(i)
		if err != nil {
			continue
		}

		widget, ok := child.(*gtk.Box)
		if !ok {
			continue
		}

		name, err := widget.GetName()
		if err == nil && name != "" {
			order = append(order, name)
		}
	}

	return order
}

// ApplyTabOrder reorders notebook pages to match settings.Window.TabOrder (persistence
// happens via the page-reordered handler).
func (tm *TabManager) ApplyTabOrder() {
	order := tm.settings.Window.TabOrder

	nPages := tm.notebook.GetNPages()
	pageMap := make(map[string]*gtk.Box)

	for i := range nPages {
		child, err := tm.notebook.GetNthPage(i)
		if err != nil {
			continue
		}

		widget, ok := child.(*gtk.Box)
		if !ok {
			continue
		}

		name, err := widget.GetName()
		if err == nil && name != "" {
			pageMap[name] = widget
		}
	}

	for i, name := range order {
		if child, ok := pageMap[name]; ok {
			tm.notebook.ReorderChild(child, i)
		}
	}
}

// ApplyCurrentPage selects the tab persisted in settings.Window.CurrentPage, silently ignoring out-of-range indices.
func (tm *TabManager) ApplyCurrentPage() {
	tm.ApplySelectedPage(tm.settings.Window.CurrentPage)
}

// ApplySelectedPage selects page but silently ignores out-of-range indices so persisted settings can never crash the UI.
func (tm *TabManager) ApplySelectedPage(page int) {
	if page >= 0 && page < tm.notebook.GetNPages() {
		tm.notebook.SetCurrentPage(page)
	}
}

// GetTabNumberByName resolves name to its notebook index by matching the page's widget
// name; returns -1 when no match exists (nameless or non-Box pages are skipped).
func (tm *TabManager) GetTabNumberByName(name string) int {
	nPages := tm.notebook.GetNPages()
	for i := range nPages {
		child, err := tm.notebook.GetNthPage(i)
		if err != nil {
			continue
		}

		widget, ok := child.(*gtk.Box)
		if !ok {
			continue
		}

		widgetName, err := widget.GetName()
		if err == nil && widgetName == name {
			return i
		}
	}

	return -1
}

// ConnectReorderHandler wires the page-reordered signal so a notebook page reorder updates settings.Window.TabOrder.
func (tm *TabManager) ConnectReorderHandler() {
	tm.notebook.Connect("page-reordered", func(_ *gtk.Notebook, _ gtk.IWidget, _ uint) {
		if !widgets.IsAlive(tm.window) {
			return
		}

		tm.settings.Window.TabOrder = tm.GetTabOrder()

		tm.settings.Window.CurrentPage = tm.notebook.GetCurrentPage()
		if err := tm.settings.AsyncSave(); err != nil {
			log.Error().Err(err).Msg("Failed to save tab order")
		}
	})
}

// ConnectSwitchHandler wires the switch-page signal to persist the new current page index.
func (tm *TabManager) ConnectSwitchHandler() {
	tm.notebook.Connect(
		"switch-page",
		func(
			_ *gtk.Notebook,
			_ gtk.IWidget,
			pageNum uint,
		) {
			if !widgets.IsAlive(tm.window) {
				return
			}

			tm.settings.Window.CurrentPage = int(pageNum)
			if err := tm.settings.AsyncSave(); err != nil {
				log.Error().Err(err).Msg("Failed to save current page")
			}
		},
	)
}
