---
title: BubbleList 消息流
---
# BubbleList 消息流

BubbleList 在有界高度内滚动，只构建视口附近的消息。列表按消息键保留已测高度。用户停留在底部时，列表跟随新增消息。向上滚动阅读时，列表保留当前消息的位置。

## 在线体验

<GalleryPreview component="BubbleList" />

## 长列表追加

消息量大时，用 `BubbleListOf` 读取按键维护的集合。用 `Insert(-1, key, message)` 追加消息，用 `Patch` 更新流式输出的末条消息。列表按可见消息读取内容，高度变化会参与锚点和贴底计算。旧的按下标入口在数据变化时重新索引，开销随条数线性增长。

## 示例代码

<!--@include: ./_gen/bubblelist-examples.md-->

## API

<!--@include: ./_gen/bubblelist-api.md-->

## 相关链接

- [ui Go API](/reference/api/ui)
