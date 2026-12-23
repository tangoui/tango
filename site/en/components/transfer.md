# Transfer

## API

Use `TransferOf(c, items, target)` with a keyed item collection or view and a collection of target keys. Publish changes to item keys, labels and disabled state with collection edits. The target collection tracks membership and order.

```go
import "github.com/tangoui/tango/ui"

var items = ui.NewCollection(ui.Entry[string, ui.TransferItem]{Key: "a", Val: ui.TransferItem{Key: "a", Title: "Item A"}})
var target = ui.NewCollection[string, struct{}]()

func transfer(c *ui.Context) {
    ui.TransferOf(c, items, target).Titles("Available", "Selected")
}
```

[Full component reference](/components/transfer)

Choose Arco Design and switch light or dark mode in the component playground. The screenshot catalog lists the available Arco variants. [Playground](/components/playground) · [Component screenshots](/components/screenshots)
