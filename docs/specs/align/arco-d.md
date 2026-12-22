# Arco 对齐 · 日期表单、Pro 与图标

| 组件 | 对齐 | 差异 |
| --- | --- | --- |
| DatePicker、RangePicker、DateTimePicker | 24 px 圆形选中日期、主色范围、圆角面板、禁用底色与星期文字 | Tango 按区域设置确定每周起始日，保留日期网格、禁用日期、预设和多选结构。面板宽度与标题边距受现有布局字段影响。 |
| TimePicker、TimeRangePicker | 64 px 时间列、24 px 日期时间项、选中与悬停填充 | 独立滚动列、列间分隔、确认按钮按 Tango 公共交互实现。 |
| Form、FormItem | 标签颜色、20 px 项间距、12 px 校验文字、8 px 行内间距 | 保留 Form 的信号绑定、验证触发及各布局语义。 |
| Upload、DropZone | 80 px 图片卡片、2 px 圆角、拖拽区背景及状态边框、操作图标颜色 | 保留多种上传列表、拖拽、进度与错误交互。拖拽图标和列表内距沿用框架布局。 |

## Pro 与特有组件

Arco Design React 2.66.20 中无直接对应的 Pro 组件，沿用 Tango 的 Ant Design Pro v6 结构，从 Arco 全局和组件令牌得到颜色、字号、圆角、阴影及间距。包括 ProLayout、ProTable、EditableProTable、CellEditorTable、RowEditorTable、ProCard、ProDescriptions、ProList、ProForm、StepsForm、ModalForm、DrawerForm、QueryFilter、LightFilter、LoginForm 和 FooterToolbar。

无对应的桌面扩展包括 Dock、StatusBar、TitleBar、WindowControls、Menubar、HotkeyInput、NotificationCenter、Command、CheckCard 等。编辑器、终端、DiffView、CodeBlock、Markdown、RichText、LogView、JSONView 和图表继续使用自身结构与绘制算法，并继承当前 Arco 的主题表面、语义色和尺寸。CodeBlock 另使用 Arco 排版的代码表面和边框。移动端组件仍使用 Tango 的移动端设计语言及主题桥接。

## 图标

参考包的 `icon/icons.json` 明确列出 240 个 outline、33 个 fill、4 个 color。生成的集合包含 273 个正式归类的单色图标。另有 5 个未在该清单归类的导出图标（Archive、Attachment、CalendarClock、Launch、Palette），本批按官方 outline/fill 分类取集合。参考包中的 MIT 许可证随生成文件提供。

生成器用独立 Node 脚本从编译后的 React 组件提取 SVG，以 `pathkit-wasm@1.0.0` 依照 SVG 描边的平头、尖角、显式圆角和变换展开为填充轮廓，XML 解析使用 `@xmldom/xmldom@0.9.12`。Go 生成端复用既有偶奇填充转换和静态图标结构。运行时使用 Go 填充路径。生成后的 Arco 图标固定官方描边外形，`DrawOpts.StrokeWidth` 对这些图标无效。

110 个既有语义图标映射到 Arco。以下 36 个沿用 Tango 自带图形，因分类清单内缺少确定的同语义图形或缺少对应变体：

AutoLayout、BarChart、Bookmark、CheckAll、ChevronsUpDown、Clear、CloudUpload、ColumnHeight、Comment、Cpu、Database、FileAdd、FileText、FilterFilled、Flag、FolderOpen、Form、Inbox、Key、Logout、PanelLeft、Paperclip、PieChart、Profile、Restore、Shop、Sliders、Sparkles、SplitPane、SwapVertical、Table、Terminal、VerticalAlignBot、VerticalAlignMid、VerticalAlignTop、WrapText。

## 验证

- 273 个原始 SVG 与生成前的填充轮廓在 Chromium 144 px 下逐个比对，最大覆盖误差 1.9224%。
- 20 个抽样描边图标与 Tango CPU 光栅对照，最大覆盖误差 1.24%，4% 门槛全部通过。改变运行时描边宽度后光栅与原生成图一致。
- 日期、时间、表单和上传均使用官方 React 的亮暗参考截图，与 Tango gallery 并排核对。参考包及其校验和见 [arco-reference.md](arco-reference.md)。
