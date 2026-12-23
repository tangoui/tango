# Masonry

## API

Use `MasonryOf(c, view, render)` to bind a keyed collection or derived view. Its placement and height cache follow stable keys, and collection edits publish the changed items. `Virtual(height)` limits building to items near the viewport. `ColumnsAt` configures responsive columns, and `EstimatedHeight` provides initial placement before measurements.

```go
import "github.com/tangoui/tango/ui"

var cards = ui.NewCollection(ui.Entry[string, string]{Key: "a", Val: "Card A"})

func masonry(c *ui.Context) {
    ui.MasonryOf(c, cards, func(key, title string) {
        ui.Text(c, title)
    }).Columns(2).Gutter(12).EstimatedHeight(96).Virtual(360).Show()
}
```

[Full component reference](/components/masonry)

Choose Arco Design and switch light or dark mode in the component playground. The screenshot catalog lists the available Arco variants. [Playground](/components/playground) · [Component screenshots](/components/screenshots)
