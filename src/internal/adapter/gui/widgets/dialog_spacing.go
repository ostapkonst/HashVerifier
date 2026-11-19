package widgets

import (
	"fmt"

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
// intact. The action-area border is an outer margin inside the content area, so matching it
// to the content box's own inset aligns the buttons with the dialog content; a direct
// Box.SetSpacing does not survive because GTK re-applies button-spacing on every style
// update, so both values go through CSS.
func pinDialogRowSpacing(dialog *gtk.Dialog, inset int) {
	provider, err := gtk.CssProviderNew()
	if err != nil {
		MustWidget("CssProvider", "pinDialogRowSpacing", err)
	}

	css := fmt.Sprintf(`
		dialog {
			-GtkDialog-action-area-border: %d;
			-GtkDialog-button-spacing: %d;
		}
	`, inset, dialogButtonGap)

	if err := provider.LoadFromData(css); err != nil {
		MustWidget("CssProvider.LoadFromData", "pinDialogRowSpacing", err)
	}

	styleContext, err := dialog.GetStyleContext()
	if err != nil {
		MustWidget("StyleContext", "pinDialogRowSpacing", err)
	}

	styleContext.AddProvider(provider, gtk.STYLE_PROVIDER_PRIORITY_APPLICATION)
}
