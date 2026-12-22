---
title: BubbleList 消息流
---
# BubbleList 消息流

BubbleList 在有界高度内滚动，只构建视口附近的消息。列表按消息键保留已测高度。用户停留在底部时，列表跟随新增消息。向上滚动阅读时，列表保留当前消息的位置。

## 在线体验

<GalleryPreview component="BubbleList" />

## 长列表追加

消息量大时，用 `BubbleListOf` 读取按键维护的集合。用 `Insert(-1, key, message)` 追加消息，用 `Patch` 更新流式输出的末条消息。列表按可见消息读取内容，高度变化会参与锚点和贴底计算。按下标入口适合小列表，长消息流优先使用集合。

```go
import "github.com/tangoui/tango/ui"

var messages = ui.NewCollection[string, string]()

func appendMessage(key, text string) {
    messages.Insert(-1, key, text)
}

func appendChunk(key, chunk string) {
    messages.Patch(key, func(old string) string { return old + chunk })
}

func chat(c *ui.Context) {
    ui.BubbleListOf(c, messages, func(key, message string) {
        ui.Text(c, message)
    })
}
```

## 示例代码

<!--@include: ./_gen/bubblelist-examples.md-->

## API

<!--@include: ./_gen/bubblelist-api.md-->

## 相关链接

- [ui Go API](/reference/api/ui)
