# TreeSelect

## API

Use `TreeSelectOf(c, selected, tree, expanded)` with a selection signal, a keyed tree view, and a collection of expanded keys. Publish node changes as edits to the source collection. Build the tree with `ui.Children` outside the page function.

```go
import "github.com/tangoui/tango/ui"

var selected = ui.NewSignal("")
var nodes = ui.NewCollection(ui.Entry[string, ui.TreeSelectNode]{Key: "a", Val: ui.TreeSelectNode{Label: "A", Value: "a"}})
var tree = ui.Children(nodes, func(key string, node ui.TreeSelectNode) (string, bool) { return "", false })
var expanded = ui.NewCollection[string, struct{}]()

func treeSelect(c *ui.Context) {
    ui.TreeSelectOf(c, selected, tree, expanded).Placeholder("Choose a node")
}
```

[Full component reference](/components/treeselect)

Choose Arco Design and switch light or dark mode in the component playground. The screenshot catalog lists the available Arco variants. [Playground](/components/playground) · [Component screenshots](/components/screenshots)
