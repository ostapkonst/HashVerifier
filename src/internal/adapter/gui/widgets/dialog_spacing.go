package widgets

// #cgo pkg-config: gtk+-3.0
// #include <gtk/gtk.h>
//
// #ifndef HV_DIALOG_SPACING_HELPERS
// #define HV_DIALOG_SPACING_HELPERS
// static gint hv_dialog_content_area_border(GtkWidget *w) {
//   gint border = 0;
//   gtk_widget_style_get(w, "content-area-border", &border, NULL);
//   return border;
// }
// #endif
import "C"

import (
	"fmt"
	"unsafe"

	"github.com/gotk3/gotk3/gtk"
)

// dialogInset is the content and action-row inset shared by the list dialogs;
// flatpakDialogInset is the wider inset used by the Flatpak warning dialog;
// dialogButtonGap is the space between the action buttons.
const (
	dialogInset        = 8
	flatpakDialogInset = 12
	dialogButtonGap    = 8
)

// pinDialogRowSpacing pins only the bottom action row, leaving the theme's content padding
// intact. The row sits inside the content area's border, so the action-area border is reduced
// by that value; direct Box.SetSpacing does not survive because GTK re-applies button-spacing
// on every style update, so both values go through CSS.
func pinDialogRowSpacing(dialog *gtk.Dialog, inset int) {
	actionBorder := max(0, inset-dialogContentAreaBorder(dialog))

	provider, err := gtk.CssProviderNew()
	if err != nil {
		MustWidget("CssProvider", "pinDialogRowSpacing", err)
	}

	css := fmt.Sprintf(`
		dialog {
			-GtkDialog-action-area-border: %d;
			-GtkDialog-button-spacing: %d;
		}
	`, actionBorder, dialogButtonGap)

	if err := provider.LoadFromData(css); err != nil {
		MustWidget("CssProvider.LoadFromData", "pinDialogRowSpacing", err)
	}

	styleContext, err := dialog.GetStyleContext()
	if err != nil {
		MustWidget("StyleContext", "pinDialogRowSpacing", err)
	}

	styleContext.AddProvider(provider, gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
}

// dialogContentAreaBorder reads the theme's content-area-border, which GTK applies to the box
// that also contains the action row.
func dialogContentAreaBorder(dialog *gtk.Dialog) int {
	return int(C.hv_dialog_content_area_border((*C.GtkWidget)(unsafe.Pointer(dialog.GObject))))
}
