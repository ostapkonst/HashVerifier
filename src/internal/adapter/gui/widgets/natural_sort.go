package widgets

import (
	"github.com/gotk3/gotk3/gtk"

	"github.com/ostapkonst/HashVerifier/internal/platform/fs"
)

// InstallNaturalPathSort replaces GTK's locale collation on a path column with natural path order.
func InstallNaturalPathSort(listStore *gtk.ListStore, pathColumnID int) {
	listStore.SetSortFunc(pathColumnID, func(model *gtk.TreeModel, a, b *gtk.TreeIter) int {
		aPath, aOK := treeModelString(model, a, pathColumnID)
		bPath, bOK := treeModelString(model, b, pathColumnID)

		if !aOK || !bOK {
			return 0
		}

		return fs.NaturalPathCompare(aPath, bPath)
	})
}

func treeModelString(model *gtk.TreeModel, iter *gtk.TreeIter, column int) (string, bool) {
	value, err := model.GetValue(iter, column)
	if err != nil {
		return "", false
	}

	text, err := value.GetString()
	if err != nil {
		return "", false
	}

	return text, true
}
