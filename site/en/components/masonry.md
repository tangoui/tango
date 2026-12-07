# Masonry

## API

| Method | Behavior |
| --- | --- |
| `DataVersion(v int) *MasonryW` | Enables reuse of item heights and column placement across frames. |

Change `v` when `ItemHeight` or `ItemColumn` results change or when `ItemKey` changes which measurements belong to which items. Masonry receives a count and callbacks, so replacing the backing data at the same count also requires changing `v` to refresh placement.

Placement refreshes automatically when the count, column count, vertical gutter, estimated height, callback presence or measured heights change. Rendering and keys for visible items stay live. [Full component reference](/components/masonry)
