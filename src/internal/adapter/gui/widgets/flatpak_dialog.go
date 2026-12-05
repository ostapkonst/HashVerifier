package widgets

import (
	"html"
	"strings"

	"github.com/gotk3/gotk3/gtk"

	"github.com/ostapkonst/HashVerifier/internal/platform/flatpak"
)

// flatpakContentGap separates the warning text from the suppression checkbox.
const flatpakContentGap = 14

// ShowFlatpakSandboxWarningDialog explains Flatpak sandbox limits and returns true iff the
// user accepts AND opts to suppress it.
func ShowFlatpakSandboxWarningDialog(parent *gtk.Window) bool {
	dialog, err := gtk.DialogNew()
	if err != nil {
		MustWidget("Dialog", "ShowFlatpakSandboxWarningDialog", err)
	}
	defer dialog.Destroy()

	pinDialogRowSpacing(dialog, dialogInset)

	dialog.SetTitle("Flatpak Sandbox Warning")
	dialog.SetTransientFor(parent)
	dialog.SetModal(true)
	dialog.SetResizable(false)
	dialog.AddButton("_Continue", gtk.RESPONSE_ACCEPT) //nolint:errcheck

	contentArea, err := dialog.GetContentArea()
	if err != nil {
		MustWidget("ContentArea", "ShowFlatpakSandboxWarningDialog", err)
	}

	vbox, err := gtk.BoxNew(gtk.ORIENTATION_VERTICAL, flatpakContentGap)
	if err != nil {
		MustWidget("Box", "ShowFlatpakSandboxWarningDialog", err)
	}

	vbox.SetMarginStart(dialogInset)
	vbox.SetMarginEnd(dialogInset)
	vbox.SetMarginTop(dialogInset)
	vbox.SetMarginBottom(dialogInset)

	messageLabel, err := gtk.LabelNew("")
	if err != nil {
		MustWidget("Label", "ShowFlatpakSandboxWarningDialog", err)
	}

	filesystems := flatpak.GetFilesystems()

	var accessibleList strings.Builder

	if len(filesystems) > 0 {
		for _, fs := range filesystems {
			accessibleList.WriteString("• ")
			accessibleList.WriteString(escapePangoMarkup(fs))
			accessibleList.WriteString("\n")
		}
	} else {
		accessibleList.WriteString("No host filesystem access listed.\n")
	}

	var fullHostAccess string

	if appID := flatpak.GetAppID(); appID != "" {
		fullHostAccess = "\n\n<b>Full host filesystem access (current user):</b>\n" +
			"<tt>flatpak override --user --filesystem=host " + escapePangoMarkup(appID) + "</tt>\n" +
			"Restart the application after changing permissions."
	}

	messageLabel.SetMarkup(
		"<span size='large' weight='bold'>Running in Flatpak Sandbox</span>\n\n" +
			"This application is running in a sandboxed environment with limited access.\n\n" +
			"<b>Current file system access:</b>\n" +
			accessibleList.String() +
			"\n<b>To access other locations:</b>\n" +
			"Use a tool like <b>Flatseal</b> to grant additional permissions manually." +
			fullHostAccess,
	)
	messageLabel.SetXAlign(0)
	messageLabel.SetYAlign(0)
	messageLabel.SetSelectable(true)
	messageLabel.SetLineWrap(true)
	messageLabel.SetMaxWidthChars(80)

	suppressCheckbox, err := gtk.CheckButtonNewWithLabel("Don't show this warning again")
	if err != nil {
		MustWidget("CheckButton", "ShowFlatpakSandboxWarningDialog", err)
	}

	vbox.PackStart(messageLabel, true, true, 0)
	vbox.PackEnd(suppressCheckbox, false, false, 0)
	contentArea.PackStart(vbox, true, true, 0)
	dialog.ShowAll()
	response := dialog.Run()

	return response == gtk.RESPONSE_ACCEPT && suppressCheckbox.GetActive()
}

func escapePangoMarkup(s string) string {
	return html.EscapeString(s)
}
