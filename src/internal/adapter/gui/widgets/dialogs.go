package widgets

import (
	"fmt"
	"strings"

	"github.com/gotk3/gotk3/gtk"

	"github.com/ostapkonst/HashVerifier/internal/domain/algorithm"
	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// maxErrorDialogRunes caps the message shown by ShowError so a long error chain
// cannot grow the dialog beyond the screen; generous enough for a full chain.
const maxErrorDialogRunes = 1000

// tableSelectionHint lists the multi-select gestures shared by the Exclude and Discover dialogs.
const tableSelectionHint = "Shift+Click: range · Ctrl+Click: toggle · Ctrl+A: select all"

// ShowError displays a blocking modal error dialog with an OK button and returns once the user dismisses it.
func ShowError(parent *gtk.Window, title, message string) {
	dialog := gtk.MessageDialogNew(
		parent,
		gtk.DIALOG_MODAL,
		gtk.MESSAGE_ERROR,
		gtk.BUTTONS_OK,
		"%s", truncateForDialog(message),
	)
	defer dialog.Destroy()

	dialog.SetTitle(title)
	dialog.Run()
}

// truncateForDialog caps s at maxErrorDialogRunes runes and marks the cut, so
// multi-byte UTF-8 (paths, localized errors) is never split mid-character.
func truncateForDialog(s string) string {
	runes := []rune(s)
	if len(runes) <= maxErrorDialogRunes {
		return s
	}

	return string(runes[:maxErrorDialogRunes]) + "...[truncated]"
}

// ShowConfirmOverwriteDialog asks the user to overwrite an existing file and returns true only on Yes.
func ShowConfirmOverwriteDialog(parent *gtk.Window, filename fs.CleanPath) bool {
	dialog := gtk.MessageDialogNew(
		parent,
		gtk.DIALOG_MODAL,
		gtk.MESSAGE_WARNING,
		gtk.BUTTONS_YES_NO,
		"File already exists:\n%s\n\nDo you want to overwrite it?", filename.String(),
	)
	defer dialog.Destroy()

	dialog.SetTitle("File Already Exists")

	return dialog.Run() == gtk.RESPONSE_YES
}

// ShowConfirmDialog asks a yes/no question about a potentially destructive action and returns true only on Yes.
func ShowConfirmDialog(parent *gtk.Window, title, message string) bool {
	dialog := gtk.MessageDialogNew(
		parent,
		gtk.DIALOG_MODAL,
		gtk.MESSAGE_WARNING,
		gtk.BUTTONS_YES_NO,
		"%s", message,
	)
	defer dialog.Destroy()

	dialog.SetTitle(title)

	return dialog.Run() == gtk.RESPONSE_YES
}

// SelectDirectoryDialog opens a modal folder picker seeded at folder; the bool is true only when the user accepts.
func SelectDirectoryDialog(parent *gtk.Window, title string, folder fs.CleanPath) (fs.CleanPath, bool) {
	dialog, err := gtk.FileChooserDialogNewWith2Buttons(
		title,
		parent,
		gtk.FILE_CHOOSER_ACTION_SELECT_FOLDER,
		"_Cancel",
		gtk.RESPONSE_CANCEL,
		"_Open",
		gtk.RESPONSE_ACCEPT,
	)
	if err != nil {
		MustWidget("FileChooserDialog", "SelectDirectoryDialog", err)
	}
	defer dialog.Destroy()

	dialog.SetCurrentFolder(folder.String())

	if dialog.Run() == gtk.RESPONSE_ACCEPT {
		return fs.NewOptionalCleanPath(dialog.GetFilename()), true
	}

	return fs.CleanPath{}, false
}

// SelectFilesDialog opens a modal multi-file picker seeded at folder and returns the chosen paths;
// the bool is true only when the user accepts. An empty folder leaves the chooser at its default.
func SelectFilesDialog(parent *gtk.Window, title string, folder fs.CleanPath) ([]fs.CleanPath, bool) {
	dialog, err := gtk.FileChooserDialogNewWith2Buttons(
		title,
		parent,
		gtk.FILE_CHOOSER_ACTION_OPEN,
		"_Cancel",
		gtk.RESPONSE_CANCEL,
		"_Open",
		gtk.RESPONSE_ACCEPT,
	)
	if err != nil {
		MustWidget("FileChooserDialog", "SelectFilesDialog", err)
	}
	defer dialog.Destroy()

	dialog.SetSelectMultiple(true)
	dialog.SetCurrentFolder(folder.String())

	if dialog.Run() != gtk.RESPONSE_ACCEPT {
		return nil, false
	}

	rawFiles, err := dialog.GetFilenames()
	if err != nil {
		MustWidget("FileChooserDialog", "SelectFilesDialog:GetFilenames", err)
	}

	files := make([]fs.CleanPath, 0, len(rawFiles))

	for _, rawFile := range rawFiles {
		if path := fs.NewOptionalCleanPath(rawFile); !path.IsZero() {
			files = append(files, path)
		}
	}

	return files, true
}

// OpenFileDialog seeds the picker at path and infers algorithm filters from its extension; bool signals accept.
func OpenFileDialog(parent *gtk.Window, title string, path fs.CleanPath) (fs.CleanPath, bool) {
	dialog, err := gtk.FileChooserDialogNewWith2Buttons(
		title,
		parent,
		gtk.FILE_CHOOSER_ACTION_SAVE,
		"_Cancel",
		gtk.RESPONSE_CANCEL,
		"_Open",
		gtk.RESPONSE_ACCEPT,
	)
	if err != nil {
		MustWidget("FileChooserDialog", "OpenFileDialog", err)
	}
	defer dialog.Destroy()

	folder, filename := SplitPath(path)
	dialog.SetCurrentFolder(folder.String())
	dialog.SetCurrentName(filename)
	AddFileFilters(dialog, filename)

	if dialog.Run() == gtk.RESPONSE_ACCEPT {
		return fs.NewOptionalCleanPath(dialog.GetFilename()), true
	}

	return fs.CleanPath{}, false
}

// OpenAnyFileDialog seeds the picker at path with no extension filter; bool signals accept.
func OpenAnyFileDialog(parent *gtk.Window, title string, path fs.CleanPath) (fs.CleanPath, bool) {
	dialog, err := gtk.FileChooserDialogNewWith2Buttons(
		title,
		parent,
		gtk.FILE_CHOOSER_ACTION_SAVE,
		"_Cancel",
		gtk.RESPONSE_CANCEL,
		"_Open",
		gtk.RESPONSE_ACCEPT,
	)
	if err != nil {
		MustWidget("FileChooserDialog", "OpenAnyFileDialog", err)
	}
	defer dialog.Destroy()

	folder, filename := SplitPath(path)
	dialog.SetCurrentFolder(folder.String())
	dialog.SetCurrentName(filename)

	if dialog.Run() == gtk.RESPONSE_ACCEPT {
		return fs.NewOptionalCleanPath(dialog.GetFilename()), true
	}

	return fs.CleanPath{}, false
}

// SaveFileDialog seeds the save-as picker at path; ext narrows the filter to that algorithm when known.
func SaveFileDialog(parent *gtk.Window, title string, path fs.CleanPath, ext string) (fs.CleanPath, bool) {
	dialog, err := gtk.FileChooserDialogNewWith2Buttons(
		title,
		parent,
		gtk.FILE_CHOOSER_ACTION_SAVE,
		"_Cancel",
		gtk.RESPONSE_CANCEL,
		"_Save",
		gtk.RESPONSE_ACCEPT,
	)
	if err != nil {
		MustWidget("FileChooserDialog", "SaveFileDialog", err)
	}
	defer dialog.Destroy()

	folder, filename := SplitPath(path)
	dialog.SetCurrentFolder(folder.String())
	dialog.SetCurrentName(filename)

	if ext != "" {
		if a, algoErr := algorithm.AlgorithmFromExtension(ext); algoErr == nil {
			pattern := "*" + a.Extension()

			filter, err := gtk.FileFilterNew()
			if err != nil {
				MustWidget("FileFilter", "SaveFileDialog", err)
			}

			filter.SetName(fmt.Sprintf("%s (%s)", a.DisplayName(), pattern))
			filter.AddPattern(pattern)
			filter.AddPattern(strings.ToUpper(pattern))
			dialog.AddFilter(filter)
			dialog.SetFilter(filter)
		}
	}

	if dialog.Run() == gtk.RESPONSE_ACCEPT {
		return fs.NewOptionalCleanPath(dialog.GetFilename()), true
	}

	return fs.CleanPath{}, false
}
