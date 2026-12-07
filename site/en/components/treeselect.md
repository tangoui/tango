# TreeSelect

## API

| Method | Behavior |
| --- | --- |
| `DataVersion(v int) *TreeSelectW` | Enables caching for value and parent indexes and visible dropdown row ranges. |

Change `v` after editing values or replacing, adding or removing children in place, including children supplied by `LoadData`. A new top-level slice identity or length also refreshes the cache. Labels, `Disabled` and `IsLeaf` stay live. Change `v` when a label edit affects default search matches.

Expanded keys, search text and virtualization settings refresh row ranges automatically. `FilterTreeNode` runs live during search, and `LoadData` keeps polling while a load is pending. The cache retains node slices until the data is replaced or the component state is released. [Full component reference](/components/treeselect)
