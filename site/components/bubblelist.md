---
title: BubbleList 消息流
---
# BubbleList 消息流

BubbleList 在有界高度内滚动，只构建视口附近的消息。列表按消息键保留已测高度。用户停留在底部时，列表跟随新增消息。向上滚动阅读时，列表保留当前消息的位置。

## 在线体验

<GalleryPreview component="BubbleList" />

## 长列表追加

消息上万条时请使用 `DataVersion`。不传时组件每帧都要对全部消息调用 `key`，10 万条每帧要十几毫秒；传入后平稳帧不再逐条调用。

每帧传入当前 `DataVersion`。只在列表尾部追加时，可以同时传入 `AppendFrom`。它接收追加前的版本和消息条数。当前版本必须恰好比上一版本大 1，已有消息的键和顺序必须保持原样。

```go
list := ui.BubbleList(c, len(messages), key, item, layout.H(480)).
    DataVersion(version)
if tailAppend {
    list.AppendFrom(previousVersion, previousCount)
}
```

同一版本在本帧再次构建时，可继续传入同一个提示。前插、删除、替换、重排或旧键变化时，只调用 `DataVersion` 并更新版本，组件会读回全部键。缓存版本或条数不符、版本跳跃、回退或条数没有增长时，也会读回全部键。可见消息仍会重新构建，高度变化会参与锚点和贴底位置计算。

## 示例代码

<!--@include: ./_gen/bubblelist-examples.md-->

## API

<!--@include: ./_gen/bubblelist-api.md-->

## 相关链接

- [ui Go API](/reference/api/ui)
