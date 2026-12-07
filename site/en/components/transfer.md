# Transfer

## API

| Method | Behavior |
| --- | --- |
| `DataVersion(v int) *TransferW` | Enables caching for the item key index, source and target lists, duplicate counts and search matches. |

Change `v` after editing an item's `Key`, `Title` or `Disabled` in place. Changing the item slice identity or length refreshes the item cache. Target keys, target order and search queries refresh their results automatically. Checked keys, the widget's disabled state and custom rendering stay live. `TreeSource` continues to derive items from the current tree.

The cache retains the previous item slice until it is replaced or the component state is released. [Full component reference](/components/transfer)
