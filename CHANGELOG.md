# 更新日志

本文件记录 Tango 各版本的用户可见变化，格式遵循 [Keep a Changelog](https://keepachangelog.com/zh-CN/1.1.0/)，版本号遵循 [语义化版本](https://semver.org/lang/zh-CN/)。Go 模块、`cmd/tan` 与 `@tangoui/runtime` 使用同一个版本号，见 [docs/release.md](docs/release.md)。

## [未发布]

## [0.8.6] - 2026-12-28

### 修复

- 富文本（`ui.RichText`，以及用它显示正文的 Markdown 和聊天气泡）的文字里含有不换行空格（U+00A0）或其他非普通空格（如 U+2003、U+202F）时，窗口会卡死。从网页或文档复制来的文字常带这类空格。现在可以正常显示。

## [0.8.5] - 2026-12-25

### 修复

- 自绘界面里，同一个元素的填充和边框同时改变大小时，偶尔会被判断为没有变化，屏幕上留下旧画面。随机改变宽度的测试中，约每两万次出现一次。现在每次变化都会重画。

## [0.8.4] - 2026-12-15

### 性能

- Apple Silicon 上的 Metal 窗口在上传先于绘制时直接写入共享采样纹理，避免为这批上传启动 GPU blit。五轮后台真实窗口配对中，10 万行列表升级的 footprint 增量 P50 从 132.64 降至 91.61 MiB，固定 Metal 的 Dashboard 空闲 footprint P50 从 236.00 降至 192.94 MiB。
- macOS CoreText 在长整形片段内复用字体回退查询，并直接读取可用的字形运行数组。180 段中英混排的配对测量中，换行 P50/P95 从 14.279/15.136 ms 降至 10.749/11.400 ms，单行从 12.119/12.704 ms 降至 8.658/9.074 ms。
- CPU 渲染直接混合与设备像素对齐的半透明位图，缩放时复用 Catmull–Rom 的水平滤波结果。离屏配对测试中，2 万行中英混排编辑器滚动 P95 在 macOS、Windows、Linux 上分别由 1.421、2.692、6.508 ms 降至 0.879、1.438、4.814 ms。100 页 PPTX 滚动 P95 分别由 8.439、19.114、31.821 ms 降至 5.514、12.091、22.224 ms。
- CPU 渲染复用实线描边的直边覆盖率，并批量写入圆角填充中完整覆盖的像素。Gallery Dashboard 主动翻页 P95 在 macOS、Windows、Linux 上分别由 1.702、3.646、8.344 ms 降至 0.980、2.332、6.241 ms。
- Windows D3D11 在画面和尺寸相同时复用已提交的交换链帧。win-209 非激活窗口五对测量中，500 页 PDF 首屏到提交的逐对中位数快 7.51 ms，到 DXGI 显示反馈快 15.95 ms。设置 `TANGO_FRAME_TRACE=windows` 可记录帧调度、渲染、Present1 和 DXGI 显示反馈。

## [0.8.3] - 2026-12-12

### 性能

- CPU 渲染的半透明组（`PushOpacity` 等离屏组）改为按组内实际绘制内容的设备像素边界分配离屏缓冲，不再按父裁剪范围整块分配；空闲缓冲按尺寸跨组、跨帧复用（最多 32 个、合计 16 MiB）。24 个半透明组的基准从约 1.14 s 降到 4.5 ms，分配从 57.6 MB 降到几十字节。
- CPU 渲染绘制不透明图片时，若与设备像素 1∶1 对齐、无圆角蒙版且可见区域不含透明像素，直接逐行复制像素，不再逐像素采样混合；旋转、分数坐标和放大仍走原采样路径。1000 × 800 不透明位图从约 497 ms 降到 26 ms。
- CPU 渲染按 `Runner` 收集的损伤区域只重放并提交变化部分，其余像素保留；首帧、尺寸或主题变化、背景模糊、依赖目标内容的操作及损伤过大时仍整帧重绘。小矩形损伤帧从约 4 ms 降到 0.03 ms。
- 实际应用（一页办公）CPU 无头压力测试五对配对：Windows 上 100 页演示滚动 P95 从 113 降到 54 ms、500 页 PDF 从 82 降到 15 ms，Linux 上 PDF 滚动 P95 从 29 降到 6 ms；所有改动均有逐像素回归测试。

### 新增

- 实验性 API `(*paint.CPU).RenderDamage(list, size, scale, damage)`：只重放给定设备像素矩形内的绘制并保留其余像素，返回是否退回了整帧重绘。

## [0.8.2] - 2026-12-10

### 性能

- Windows 上 D3D11 渲染器的四个着色器（quad/present 的顶点和像素着色器，SM4 与 SM5 各一套）改为构建时预编译成 DXBC 内嵌，启动时不再调用 `D3DCompile`（其中 quad 像素着色器单独就要约 427 ms）。实测 `uihost.Open` 从约 478 ms 降到 38 ms，进程启动到首帧呈现从约 523 ms 降到 80 ms。修改着色器源码后用 `go generate ./internal/render/gpu/d3d11` 重新生成，测试会校验源码哈希与内嵌产物一致。

### 新增

- 设置环境变量 `TANGO_STARTUP_TRACE=1` 时把界面启动各阶段（Windows 上的窗口类注册与创建、D3D11 设备与着色器、DirectWrite 初始化，以及首次构建）的耗时打印到标准错误，便于排查冷启动；默认关闭，无额外开销。

## [0.8.1] - 2026-12-10

### 性能

- Windows 上 DirectWrite 选出的候选字体先用轻量 cmap 预查，缺字的候选不再完整解析；同一字体文件和 TTC 索引只解析一次字体表，各字重和可变坐标共享。
- 字形轮廓按需解码：`glyf`/`gvar` 只保留原始字节和偏移，用到某个字形才解码该字形及其复合部件，每张轮廓表最多缓存 128 个；CFF/CFF2 的解释结果也加了有上限的缓存。为此把 go-text/typesetting v0.3.5 的 `font`、`harfbuzz`、`shaping` 包内置为 `internal/gotext`（保留原 BSD-3-Clause 许可），其余包仍用上游模块，`go.mod` 不含 replace。字形边界、advance、轮廓和塑形结果与上游逐项对照一致，三平台渲染逐像素一致。
- 效果：Windows 默认中文界面字体链三个字重的 Go 堆从约 200.8 MiB 降到 76.1 MiB，Linux 从 54.4 降到 21.5 MiB，Windows 首次出字从约 118 ms 降到 26 ms。实际应用（GoOffice）在 Windows 打开 200 页 DOCX 后工作集从约 571 降到 324 MiB，10 万行 XLSX 从约 465 降到 318 MiB。macOS 默认走 CoreText，不受影响。
- 单个字形记录损坏时只影响该字形（请求时报错），不再像上游那样整张 `glyf` 表被丢弃。

## [0.8.0] - 2026-12-09

### 新增

- 新增实验性的屏幕采集包 `sys/screencap`：`Snapshot` 截取一帧，`Record` 按 `MaxFPS`（默认 30）持续回调帧，帧为自上而下的 BGRA8 图像并带缩放比例和单调时间戳。`Options` 可指定显示器（来自 `screen.All`）、区域、是否包含鼠标指针，以及排除本进程窗口（`ExcludeOwnWindows`）。后端为 macOS ScreenCaptureKit、Windows Graphics Capture、Linux X11 XShm 和 Wayland 门户 + PipeWire；Linux 不支持排除本进程窗口，会返回 `ErrUnsupported`。新增权限 `permission.ScreenRecording` 用于检查和申请录屏授权。
- AI 技能新增「GUI 项目目录分层」参考（`references/project-layout.md`）：自绘应用变大后拆成 `internal/ui`（绘制、交互、界面状态）和 `internal/core`（文件、网络、数据，不依赖窗口），并附检查 core 是否越界依赖的命令。`ui` 模板的文件注释也指向这份说明。
- `BubbleListW.AppendFrom(previousVersion, previousCount)` 配合 `DataVersion` 增量处理纯尾部追加。传入追加前的版本和条数，并将当前版本加 1。前插、删除、替换或重排时只更新 `DataVersion`。
- `ImageW.DataVersion(v)` 可在原地修改图像像素后刷新缩略图、备用图和预览图。在每次构建时传入当前版本，改写像素后更新版本并请求一帧。已有的图片替换和直接绘制接口可照常使用。
- `MenuItem.Tip` 和 `MenuItem.Swatch`（`MenubarItem` 有同名字段）：`Tip` 在指针悬停或键盘焦点到条目时在旁边显示提示，禁用的条目也显示，可用 `\n` 分行，并作为读屏软件读出的描述；`Swatch` 在图标位置显示颜色，单独使用是小色块，和 `Icon` 一起用是图标下方的色条。Dropdown、Menu 弹出子菜单、Menubar 和 ContextMenuAt 都支持。这两个字段是 Tango 在 antd 之外的扩展。
- `AvatarGroupW.Items(n, item)` 按索引构建头像：配合 `Max`，每帧只构建露出的头像，被折叠的头像在「+n」浮层打开时才构建。10 万个头像的帧耗时从约 22 ms 降到约 5 µs。
- `BubbleListW.DataVersion(v)` 缓存消息键和位置，平稳帧不再逐条调用 `key`。追加、前插、删除、重排或替换消息，或 `key(i)` 的结果变化时，请更新版本号。10 万条消息滚动时每帧从约 6.2 ms 降到约 0.36 ms。

### 性能

- 无链接的可选中富文本省去首次绘制前的空链接节点复建，10 万条未版本化 BubbleList 的滚轮步由 3 遍构建降至 2 遍，Windows 配对耗时由 32.47 降至 22.33 ms。通用滚动条在偏移不变时省去复建，拖动步由 3 遍降至 2 遍，10 万项 Masonry 的 Windows 拖动耗时由 2.36 降至 1.66 ms。
- 10 万条目场景下，Transfer 复用本次构建的实时分组和勾选统计，交互耗时在 macOS、Linux（WSL）、Windows 分别由约 286、626、450 µs 降至 259、539、422 µs。Masonry 缩短高度未变化时的比较循环，分别由约 383、663、473 µs 降至 283、559、398 µs。Tree 按当前子切片长度定位可见行，分别由约 146、261、180 µs 降至 98、184、123 µs，三端均达到预算。
- BubbleList 尾部追加使用 `AppendFrom` 后，已有 10 万条消息且预生成键时，macOS、Linux（WSL）、Windows 每帧追加 1 条分别从约 1,436、2,045、6,855 µs 降到 234、388、1,050 µs，追加 10 条从约 1,854、2,328、7,253 µs 降到 699、582、1,485 µs。
- Tree 在只展开根节点时直接统计当前子切片长度，视口内复用经逐项校验的展开索引。10 万节点的虚拟树交互耗时在 macOS、Linux（WSL）、Windows 分别由约 456、1,001、767 µs 降到 146、289、508 µs。
- TreeSelect 的展开节点均位于根层时，直接读取当前子列表的长度。10 万节点的交互耗时在 macOS、Linux（WSL）、Windows 分别由约 346、1,154、2,903 µs 降到 256、851、1,702 µs。
- Transfer 减少单键勾选时的重复统计。10 万条目场景的交互耗时在 macOS、Linux（WSL）、Windows 分别由约 317、709、3,232 µs 降到 296、706、2,072 µs。
- 大幅缩小图像时加快 2×2 预滤波，输出像素逐字节一致。交替显示两张 1600×1066 的图像至 320×240 逻辑像素（2× 缩放）时，CPU 帧均值在 macOS、Linux（WSL）、Windows 分别从 3.25、7.31、6.31 ms 降至 2.05、4.88、3.70 ms。
- Bubble 复用稳定消息的 Markdown 行内解析与折行布局。10 万条消息启用 `DataVersion` 后，往返滚动在 macOS、Linux（WSL）、Windows 分别从约 342、580、453 µs/帧降至 269、509、349 µs/帧，每帧分配均从约 6,517 次降至 5,120 次。连续滚入新行的耗时分别从约 527、686、548 µs/帧降至 464、669、453 µs/帧。
- BubbleList 启用 `DataVersion` 后，测得行高时增量更新位置，并减少可见消息的构建分配。10 万条消息连续滚入新行时，每帧耗时在 macOS、Linux（WSL）、Windows 分别从约 726、973、1,019 µs 降到 572、642、650 µs，分配分别从约 10,239、9,633、9,636 次降到 8,539、7,933、7,936 次。
- 页面声明脏区时，浮层开关和移动按新旧绘制范围重画。60×30 px 无阴影浮层在 macOS、Linux（WSL）、Windows 上的开关脏区均由 19,656 降至 1,800 px²，移动时均由 39,312 降至 3,600 px²。Tooltip 关闭的脏区在三端分别由 32,500、33,068、32,358 降至 31,144、31,688、31,008 px²。
- Image 的缩略图和常规预览使用组件生成的位图推断脏区。同样的换图交互在 macOS、Linux（WSL）和 Windows 上，脏区均从 1,296,000 px²（33.75×）降到 38,400 px²（1.00×）。
- FloatButton 在悬停变色和切换图标时可保留静态阴影。macOS、Linux（WSL）和 Windows 的单按钮脏区均从 9.34× 降到 1.00×，按钮组从 2.46× 降到 0.26×。提示气泡开关时的脏区在三端分别从 19,438、20,118、19,234 px² 降到 7,811、8,491、7,607 px²。
- Table 仅在指针按下定位或保留离屏编辑器时收集单元格索引。50 行、6 列的悬停场景每帧分配在 macOS 从约 6,092 次降到 5,292 次，在 Linux（WSL）和 Windows 从约 6,091 次降到 5,291 次。每帧分别从约 235、353、1,105 µs 降到 216、348、742 µs。
- 10 万条 JSON 的首次打开减少了对嵌套数组的重复扫描。JSONView / JSONViewSource 的挂载耗时从 macOS 的 37.5 / 37.5 ms 降到 24.9 / 23.8 ms，Linux 从 42.7 / 39.2 ms 降到 26.0 / 26.2 ms，Windows 从 44.6 / 45.5 ms 降到 30.9 / 30.5 ms。
- VirtualTree 在首次按键值查找节点时才建立键索引。10 万节点已展开时，首帧从 macOS 的 4.3 ms 降到 1.2 ms，Linux 从 3.7 ms 降到 1.6 ms，Windows 从 17.3 ms 降到 4.6 ms。
- AutoComplete 复用选项标签共同前缀的宽度估算。10 万选项首次打开并输入时，macOS 从 6.3 ms 降到 4.9 ms，Linux 从 6.0 ms 降到 4.9 ms，Windows 从 33.7 ms 降到 29.1 ms。
- AutoComplete 和 Mentions 的虚拟下拉不再为求最宽选项逐个塑形全部标签：先用单字符和字符对的宽度估算，再精确测量估算最宽的几项。10 万个选项首次打开从约 3.9 s（macOS）、0.91 s（Windows）、0.63 s（Linux）降到约 14 ms、25 ms、6 ms。出现连字时下拉宽度可能比最宽选项多 1–2 px，不会更窄。
- `Command`、`Cascader`、`CascaderPanel` 的虚拟列表求宽同样改为先估算再精确测量最宽的几项。10 万项时首次打开从约 4.6 s / 4.0 s / 3.9 s（macOS）、0.65 s / 0.38 s / 0.36 s（Windows）、0.72 s / 0.45 s / 0.40 s（Linux）降到 10–50 ms；`Command` 每次改变过滤词后重新测宽也从秒级（macOS 4.7 s、Windows 2.4 s、Linux 0.67 s）降到 24–47 ms。
- 通过 `Context.Invalidator()` 从后台请求的帧（异步加载、表单异步校验、ProTable/ProForm 请求回调、确认框加载状态等）与 `Runner.Invalidate` 一样推断脏区并局部重绘，不再整帧重画。宿主自行发起、没有任何请求的重画帧仍然全量绘制。

### 修复

- macOS：没有可见窗口时 `share.Share` 也能弹出分享菜单。`tan dev` 热重载下应用代码运行在不带窗口的 worker 进程里，以前会报 “no visible window to show the share picker from”；现在会在指针处临时放一个透明、不接收点击的窗口来挂分享菜单，菜单关闭后移除。托盘等无窗口应用同样受益。
- 视频：缺少脚本支持的 libmpv（例如 Windows 上的 LGPL 构建）拒绝关闭 `load-scripts`、`osc` 选项时不再启动失败。
- 视频：修正 amd64 System V（Linux amd64、Intel Mac）上查询帧时间的调用约定，以前 libmpv 返回 -19，帧时间丢失。

## [0.7.0] - 2026-12-08

### 新增

- `tan.json` 支持 `localizedNames`，可为 macOS、iOS、Linux 及 Windows 安装包配置多语言应用显示名。MSIX 的本地化需要 Windows SDK 中的 `makepri`。
- `TransferW.DataVersion(v)` 缓存列表分组、搜索和计数。原地修改条目的键、标题或禁用状态时，请更新版本号。
- `TreeSelectW.DataVersion(v)` 缓存值索引、父节点和下拉行范围。原地改值、增删或替换子节点（含懒加载），或改标签导致默认搜索匹配变化时，请更新版本号。
- `MasonryW.DataVersion(v)` 复用项目高度和列分配。`ItemHeight`、`ItemColumn` 或用于查找测量高度的 `ItemKey` 结果变化时，请更新版本号。
- 实验性的窗口视频接口：`paint.ExternalTexture` 新增 `Video` 字段，配合 `WindowVideoSource`、`WindowVideoFrame` 等类型，可在窗口自己的 GPU 设备上（Windows D3D11、Linux OpenGL）绘制应用视频帧，并按正常绘制顺序裁剪与合成。用法见 `docs/window-video.md`。
- 固定选项的 Select 支持通过无障碍接口修改取值（含 Linux AT-SPI）。

### 修复

- TreeSelect 搜索后按回车选中，再用鼠标重新打开下拉时不再崩溃。

### 性能

- 编辑器缓冲区减少局部插入、删除和替换时的内存分配，并复用连续输入的撤销记录存储。
- HTML 语法高亮减少标签、属性和内嵌 JavaScript/CSS 分词的内存分配，降低全量高亮耗时。
- 大数据量下，Transfer 减少列表分组与勾选统计开销，Tree 和 TreeSelect 减少虚拟视口外的行处理。
- AvatarGroup 减少折叠头像的绘制准备，BubbleList 和 Masonry 减少长列表重建时的分配与数组写入。
- Image 放大显示时复用双线性缩放的中间结果，保持像素精度。
- 常用控件悬停、按下、切换焦点和打开浮层时，Runner 可自动推断脏区并局部重绘。无法确定绘制影响范围的帧继续全量重绘。

## [0.6.0] - 2026-12-05

本版新增桌面视频播放、系统媒体控制及原生库打包。

### 变更

- 实验性 `video` 包将播放位置、缓冲状态和缓冲百分比迁到 `video.Progress`。使用过开发快照、原来在 `video.Changed` 分支更新进度条、时间文字或缓冲提示的应用，需要处理 `Progress` 并读取 `Event.State`。普通进度默认每 250 ms 合并发送，`Options.ProgressInterval` 可调整间隔，负值关闭节流。载入、seek 完成和播放结束会立即发送进度快照。

### 新增

- 桌面应用可用实验性 `video` 包通过 libmpv 播放本地文件或 URL，用 `ui.Video` 显示画面。支持完整显示、裁切填充和拉伸，可在画面上叠加字幕或自定义控件。见[视频播放指南](site/guide/video.md)。
- `sys/nowplaying` 可向 macOS MediaPlayer、Windows SMTC 和 Linux MPRIS 提供曲目信息、播放状态和媒体键回调，不要求应用使用 Tango 的播放器。
- `tan.json` 新增 `nativeLibraries`：macOS 和 Windows 应用可以随包分发动态库及其许可证。见[打包指南](site/guide/packaging.md)。
- 自绘 UI 支持指定标签字体族、字距、多层阴影和文字描边；滑杆可设置轨道描边和延伸，形状边界可选择按逻辑像素取整。
- 终端视图新增 `OnPasteImage`：粘贴快捷键未读到文本时，应用可检查剪贴板，自行处理图片或文件。

- `(*App).Pointer()` 返回主鼠标键状态、逻辑屏幕坐标和光标下最前面的应用窗口，供跨窗口拖动使用。支持 macOS、Windows 和 Linux X11。Wayland 上返回 `ErrUnsupported`。
- 直接嵌入的 WebView 可以在同一应用的原生窗口之间移动，页面不重建：
  - `(*Surface).EmbedWebView(SurfaceOptions)` 在主线程创建子 WebView，创建后先隐藏，等 `PlaceEmbeddedWebView` 给出非空区域才显示；
  - `(*Surface).PlaceEmbeddedWebView(x, y, width, height)` 按窗口内容区的逻辑坐标放置子 WebView，传空矩形则隐藏；
  - `(*Surface).ReparentWebView(parent)` 把子 WebView 移到同一应用的另一个原生窗口，视图、页面和桥接连接都保持不变，未保存的输入、进行中的桥调用和沙箱 iframe 都保留。之后关闭新父窗口会连带销毁这个视图；它之前打开的子窗口仍挂在旧父窗口上；放置坐标改为相对新父窗口的内容区。
- 这三个方法都要在主线程调用。附着画布和 `tan dev` 宿主代理视图不支持，`EmbedWebView` 遇到代理时直接返回 `ErrUnsupported`。macOS（WKWebView）、Windows（WebView2）、Linux（WebKitGTK）均已实测。
- 自绘界面（`uihost`）的无边框窗口可以从边缘调整大小：在 Windows 和 Linux 上，可缩放且不带系统标题栏的窗口（`TitleBarNone`，或在这两个平台等同于它的 `TitleBarHidden`）沿四边 5 像素（`ui.ResizeBorder`）以内的按下会交给系统调整窗口大小，指针在这里显示对应的缩放光标，标题栏拖动区域自动让出这条边。窗口最大化或全屏时不生效；macOS 保留系统自带的缩放边缘，行为不变。配合 `ui.TitleBar`，一套界面代码即可在三个桌面平台使用无边框窗口。
- `ui.WindowFrameInfo` 新增 `ResizeEdges`，新增接口 `ui.WindowResizer`（`StartWindowResize(edge)`），`uihost` 窗口均已实现。
- `ui/input` 新增窗口四角使用的斜向缩放光标 `CursorResizeNWSE` 与 `CursorResizeNESW`（Windows、Linux、Android 有对应系统光标，macOS 与 iPadOS 显示默认箭头）。
- 编辑器（`ui/editor`）为更多常见文件类型提供语法高亮：JSON、JSONC、JSON5（键与字符串值分色）、TOML、diff/patch、Makefile、`go.mod`、`go.sum`、`.gitignore` 等 ignore 文件、Groovy/Gradle、Haskell、Zig、Nix、Erlang、Elm、Nim、D、汇编、GLSL、LaTeX、Vim 脚本、CMake、CSV、TSV 和日志文件，并补齐对应的扩展名与文件名关联。
- `ui/codehl` 的 `json`、`jsonc`、`json5` 代码块改用 JSON 语法着色，`jsonl` 按 JSON 着色。
- `Options.DisableReputationChecking`（Windows）：关闭 WebView2 对页面和下载的 SmartScreen 检查。默认仍开启。开启时，页面刚加载就关掉的窗口会让 WebView2 浏览器进程多留几秒，期间新开的 WebView 窗口要等它退出才显示；本机实测同一进程反复开关窗口时每次约 6 秒，打开该选项后约 0.3 秒。SmartScreen 用于拦截钓鱼和恶意网站，只建议只显示自带页面的应用打开；WebView2 会把它应用到共用同一用户数据目录的所有 WebView。

### 性能

- Windows 视频播放减少原生解码路径的内存占用，软件解码帧缓冲移出 Go 堆；DirectWrite 字体按需解析。macOS 在没有新视频帧时减少显示时钟的空唤醒。

### 修复

- Linux 在 virgl 驱动上使用 RGBA 绘制目标，修复编辑器、终端等自绘窗口已打开但内容区全黑的问题。
- Windows 上 `tan` 直接终止子进程树，不再依赖外部 `taskkill` 命令。

- Linux 上新附加到 WebView 的画布可以立即读到预期逻辑尺寸，首次 GTK 布局后会返回实际尺寸。

- Wayland 上没有有效鼠标按下手势时，`Surface.DragFiles` 会返回 `ErrDragGestureRequired`，避免 GTK 文件拖出断开 Wayland 连接。

- Linux 上调用 `Window.setSize` 后可立即通过 `Window.size` 读回请求尺寸。如果窗口管理器限制了尺寸，短暂等待后查询会返回实际值。

- Linux X11 会拒绝同一应用重复注册全局热键。键盘布局缺少按键时，错误消息会提示更换按键。`notify-demo` 改用默认键位可用的组合键。

- `tan package -format deb` 在未设置 `linux.maintainer` 时，使用应用名称和占位邮箱填充 `Maintainer`，新项目的 deb 可通过 dpkg 的必填字段检查。

- 文档站构建命令提高了 VitePress 的 Node 堆上限，避免打包时用尽默认堆。

- Windows 上 `tan dev` 的开发窗口位置文件被其他进程占用时，替换会失败，窗口位置随之丢失；现在会短暂重试。

- 可缩放的 `TitleBarHidden` 窗口在 Windows 和 Linux 上与 `TitleBarNone` 一样是无边框的，此前 WebView 页面却不能从边缘调整这类窗口的大小，现已修复。

## [0.5.1] - 2026-12-02

### 新增

- `tan`：`tan.json` 新增 `macos.sharedExecutablePackage`。设置后，macOS 应用包里的主 App 与 `macos.helperApps` 辅助 App 共用一份 Go 动态库（`Contents/Frameworks/libtango-app.dylib`），各自只保留一个原生小启动器，包 ID、可执行文件路径与 `Info.plist` 不变。带一个辅助 App 的应用安装体积和下载包约减一半。指向的包须导出 `TangoMain(int argc, char **argv)`；`go build`、Linux 与 Windows 构建不受影响，删除该字段即恢复复制可执行文件。见[打包文档](https://tangoui.github.io/tango/guide/packaging#共享可执行文件)。
- `tan sign` 与 ad-hoc 签名按共享库、辅助 App、主 App 的顺序签名。

## [0.5.0] - 2026-12-02

### 新增

#### 系统输入法（`sys/ime`，实验性）

- 新包 `sys/ime`（实验性）：用 Go 编写系统输入法，三个桌面平台共用同一套 API。在 `OnReady` 里调用 `ime.Serve(app, ime.Handler{Key: ...})` 启动宿主，所有回调都在主线程执行；`Session` 提供 `SetComposition`、`Commit`、`Caret`、`ClientApp`、`ID`，可在任意 goroutine 调用。macOS 由 InputMethodKit 承载，Windows 经通用 TSF 桥接 DLL，Linux 同时注册为 IBus 引擎和 Fcitx5 输入法。同一进程只能 `Serve` 一次，重复调用返回 `ErrServing`，平台不支持时返回 `ErrUnsupported`。
- `ime.Handler` 提供完整的会话生命周期：`Activate`、`Deactivate`、`CommitComposition`（系统要求立即结束组字），以及 `End`（会话结束时调用一次，用于释放候选窗等每会话状态，可能不经过 `Deactivate` 直接到达）。
- 修饰键与单击 Shift：`Handler.Modifier` 接收 `ModifierKey`（`Code` 区分左右，如 `ShiftLeft`、`ControlRight`、`CapsLock`），返回 true 吞掉事件，可据此实现「单击 Shift 切换中英文」。`Key` 新增 `CapsLock`、`Repeat` 字段，`Code` 按 `KeyboardEvent.code` 命名。Linux 上 Fcitx5 默认把单击左 Shift 用于切换输入法，Tango 检测到占用时会在 Fcitx5 日志里提示一次，改绑方法见打包文档。
- 输入模式：在 `tan.json` 的 `inputMethod.modes` 声明模式后，用 `ime.SetMode(app, id)` 切换、`ime.CurrentMode(app)` 读取，用户从系统输入菜单切换时回调 `Handler.ModeChanged`。macOS 的模式与系统输入源（TIS）同步，输入源 ID 为 `<应用 id>.<模式 id>`。
- 输入法菜单：`Handler.Menu` 返回 `[]ime.MenuItem`（支持勾选、禁用、分隔线），用户点选后调用 `Handler.MenuClicked(id)`。菜单出现在 macOS 输入菜单、Windows 语言栏和 IBus/Fcitx5 面板中。
- 候选列表与点选：`Session.SetCandidates(list, selected)` 设置候选；`ime.SystemDrawsCandidates()` 报告是否由系统面板绘制。Linux 的候选窗由 IBus/Fcitx5 面板绘制，用户点选后回调 `Handler.CandidateSelected(s, index)`；macOS 和 Windows 由应用自己绘制（例如用 `tango.KindOverlay` 浮层），在自绘面板被点选时调用 `Session.SelectCandidate(index)` 转交同一个回调。`Commit` 会清空当前候选列表。
- 连接名规则：`Handler.Connection` 留空时，macOS 取 `Info.plist` 的 `InputMethodConnectionName`（缺省为包 ID 加 `_Connection`）；Windows 取打包时写入的配置，未配置时 Windows 和 Linux 都用 `App.ID()` 加 `_Connection`（`Options.ID` 为空时 `App.ID()` 取 `Options.Name`），IBus 引擎名为去掉 `_Connection` 后缀的值。显式填写时须与打包配置一致。
- 输入法回调中的 panic 交给 `tango.Options.OnPanic`（未设置时写日志），无论返回值如何进程都继续运行，发布构建也一样；`Key` 或 `Modifier` panic 时按键交还客户端应用。`SetComposition` 与 `Commit` 会把无效 UTF-8 替换为 U+FFFD。
- Windows 输入法由通用 TSF 桥接 DLL 承载，应用无需编写 C++：DLL 加载进各客户端进程，经命名管道与登录会话中的 Go 宿主通信，宿主断开后最多 2 秒重连。提供 x64、ARM64 原生 DLL 及 ARM64X 转发资产；32 位客户端不在支持范围。语言栏的模式图标随任务栏深浅色主题变色，语言列表使用输入法可执行文件的图标。
- 示例 `examples/inputmethod`（Tango Pinyin）：一个玩具拼音输入法，同一份 Go 代码在三个平台运行，演示单击 Shift 切换中英文、模式与菜单、`KindOverlay` 候选窗与点选、会话结束时收起候选窗，以及把日志写到文件（输入法由系统启动，标准输出被丢弃）。

#### 输入法打包（`tan`）

- `tan.json` 新增顶层 `inputMethod`：`language`（默认 `zh-Hans`）、`icon`（菜单图标，默认用应用图标）、`connection`（默认 `<id>_Connection`）、`modes`（每项必填 `id`、`label`、`short`，可选 `icon`），以及平台子段 `windows`（`clsid`、`profile`、`langid`，默认 `0804`）和 `linux`（`ibus`、`fcitx5`，默认取应用 ID）。
- macOS：设置 `inputMethod` 后 `tan build` 生成可放入 `~/Library/Input Methods/` 的输入法应用包（自动写入 `LSBackgroundOnly` 和 InputMethodKit 所需的 `Info.plist` 键，并本地化输入菜单里的包名），应用 `id` 须含 `.inputmethod.`。模式图标按 16×16 pt 绘制，`tan build` 会对尺寸不符的 TIFF/PNG 给出警告。
- Windows：设置 `inputMethod` 后 `tan package -platform windows/amd64`（或 `windows/arm64`）生成机器级 NSIS 安装包，需要 UAC，装到 Program Files，登录时由系统启动宿主；升级时自动停止旧宿主，被占用的旧 DLL 安排在重启后删除。`clsid`、`profile` 省略时由应用 ID 稳定生成，升级须保持应用 ID 不变。tan 按应用依赖的 Tango 版本下载桥接 DLL 并校验 SHA-256；使用本地 Tango 时用环境变量 `TANGO_IME_BRIDGE_DIR` 指向自建 DLL 目录。配置了 `windows.certificate` 时 DLL、宿主和安装器一并签名。
- Linux：设置 `inputMethod` 后 `tan package -format deb` 或 `-format rpm` 生成的包会安装 IBus 组件 XML；在与目标架构相同、装有 CMake、pkg-config 和 Fcitx5 开发库的 Linux 上打包时还会构建并附带 Fcitx5 插件（包依赖相应的 Fcitx5 次版本范围），否则提示跳过插件、只生成 IBus 包。安装或卸载后需重启输入法框架。

#### 窗口与应用

- 新窗口种类 `tango.KindOverlay`：置顶、无边框，显示和点击时都不抢走原应用的键盘焦点，适合输入法候选窗和浮动提示；`tan dev` 下同样可用。仅支持 macOS 和 Windows，其他平台创建时返回 `ErrUnsupported`。macOS 浮层跟随当前 Space，应用不在前台时画布仍响应鼠标悬停；Windows 浮层不出现在任务栏和 Alt+Tab。浮层不发出失焦事件，`sys/flyout` 不能靠它自动关闭；`Parent`、`Resizable`、`TitleBar`、`AlwaysOnTop` 等选项被忽略，`SetState` 只接受 `StateNormal`。
- macOS 应用可通过 `tango.Options.StartAccessory` 在 AppKit 启动前以菜单栏应用策略启动（无 Dock 图标，仍可创建窗口），运行中再用 `appctl.SetDockVisible` 切换；其他平台忽略。示例 `examples/trayonly-demo` 演示从零窗口启动的托盘应用。
- `tan.json` 新增 `macos.helperApps`：为后台角色声明独立的嵌套应用包（每项 `name`，可选 `id`、`displayName`），`tan build` 生成 `Contents/Helpers/<name>.app`，辅助包带 `LSUIElement`、继承主 App 的版本和图标；ad-hoc 签名和 `tan sign` 先签辅助包再签主包，公证覆盖整包。每个辅助包含一份可执行文件副本，会增加包体积。
- `sys/appctl` 新增 `LaunchHelper(name, args...)`、`LaunchMain(args...)`、`HelperBundlePath(name)`、`MainBundlePath()`：在 macOS 上定位并启动辅助 App 或外层主 App；Windows 和 Linux 上 `LaunchHelper`/`LaunchMain` 用传入参数启动当前可执行文件，应用按参数区分角色，配合 `sys/single` 把重复启动交给已有实例。
- `sys/notify` 的 `Message.Data` 可携带最多 `notify.MaxDataBytes`（1024）字节的应用数据，超限时 `Send` 返回错误；`OnClickWithData(app, func(id, data string))` 在主线程交付通知 id 和数据；`RemoveDelivered(app, id)` 撤回单条通知，`RemoveAllDelivered(app)` 撤回本应用的通知。macOS 的通知数据可跨重启及点击冷启动接收；Windows 撤回当前 AUMID 的 toast 历史和本进程气泡；Linux 撤回本进程追踪的通知（通知服务须支持动作）；iOS、Android 的撤回返回 `ErrUnsupported`。`tango.AppEvent` 新增对应的 `NotificationData` 字段。

#### 自绘界面

- 开发构建（`tan dev` 或 `-tags tango_dev`）会检查必须以 `.Show()` 收尾的组件（`Tabs`、`Table`、`Menu`、`Steps`、Pro 组件等）：一轮构建结束仍未调用 `Show()` 的，在日志中按调用位置打印一次，例如 `tango/ui: TabsW created at main.go:42 is never shown; end the chain with .Show()`。发布构建不做此检查，`ui/chart` 的图表暂不在检查范围内。
- `ui` 新增状态色常量 `ui.StatusSuccess`、`ui.StatusInfo`、`ui.StatusWarning`、`ui.StatusError`、`ui.StatusProcessing`，可替代字符串字面量，拼错时编译报错。

#### 终端（`ui/terminal`、`ui/terminal/vt`，实验性）

- 全屏 TUI 支持：主屏与备用屏（`47`/`1047`/`1049`）及各自的光标保存、上下与左右边距、DEC/ANSI 模式、应用小键盘、字符集与 DEC 线框字符、制表位、双宽双高行，Unicode 15.1 字形簇按流式输入正确分段。改变列宽时主屏回滚内容自动重排，现有搜索和选区坐标随之更新。`vt.Snapshot` 新增 `Modes`、`LayoutVersion`，`vt.Modes` 新增 `AlternateScreen`、`MouseTracking`、`MouseFormat` 等字段。
- 鼠标、焦点和键盘协议：支持各种鼠标跟踪模式与编码（含 SGR 像素）、焦点上报、备用屏滚轮转方向键，以及 modifyOtherKeys 和 Kitty 键盘协议；编码函数 `vt.EncodeMouse`、`vt.EncodeFocus`、`vt.EncodeKeyWithText` 可供自定义视图使用。终端会回答设备属性、XTVERSION、XTGETTCAP 等查询；`(*vt.Terminal).SetPixelSize` 设置像素尺寸。
- OSC 8 超链接：单元格样式带 `LinkID`，用 `(*vt.Terminal).LinkURL(id)` 取地址；视图中点击链接需按住修饰键，并由应用回调打开（可调用 `sys/shell.OpenURL`）。
- Shell 集成事件：`terminal.Options.OnEvent`（及 `vt.Options.OnEvent`）按输出顺序报告 OSC 133/633 的提示符、命令输入、命令开始与结束（含退出码）、命令行文本、OSC 7 工作目录、OSC 9/777 通知和 BEL。回调在持有 VT 锁时同步调用，须立即返回且不得重入终端。`(*Terminal).JumpToPreviousPrompt`、`JumpToNextPrompt` 在主屏提示符之间跳转；`(*vt.Terminal).WorkingDirectory`、`PromptMarks` 读取当前目录和提示符位置。
- 同步输出（`?2026`）：批次内的输出合并为一帧发布，超时自动提交；宿主可调用 `(*vt.Terminal).EndSynchronizedOutput` 提前结束。
- OSC 52 剪贴板受控：`terminal.Options.ClipboardWrite`、`ClipboardRead` 设置策略（`ClipboardDefault` 为允许写、拒绝读，另有 `ClipboardAllow`、`ClipboardAsk`、`ClipboardDeny`），选 `ClipboardAsk` 时由 `Options.OnClipboardRequest` 在 UI 线程决定是否放行。
- OSC 4/10/11/12 颜色及扩展下划线：程序可改调色板和前景、背景、光标色，用 `SetBaseColors` 设置主题基色、`ColorOverrides` 读取覆盖值；`vt.Style` 新增 `Underline`（单、双、波浪、点、虚线）和 `UnderlineColor`。
- 无障碍与移动端：`terminal.ViewWithAuxKeys` 在终端上方加一行移动端键盘常缺的按键（Esc、Tab、Ctrl 和四个方向键，Ctrl 作用于下一个按键或提交的字符）；Ctrl+Tab、Ctrl+Shift+Tab 把键盘焦点移出终端；`ViewW.AnnounceOutput` 控制输出是否以礼貌方式播报给读屏软件。
- 状态重放：`(*vt.Terminal).AppendState(dst, vt.StateOptions{MaxHistory: n})` 把整个终端状态（双屏、回滚、模式、未完成的输入和同步输出批次）编码成一次性前导流，`vt.NewReplayTarget` 创建的同尺寸终端用 `Write` 或 `WriteReplay` 接收后再接续原始 PTY 输出，即可在新窗口或重连后恢复画面。前导流必须来自可信来源，未知版本或损坏的数据会被拒绝且不安装任何状态。
- 远端数据源：`terminal.NewRemote(options, terminal.RemoteOptions{...})` 让窗口显示由守护进程持有的 PTY 和权威 VT；`Options.Conn` 实现 `terminal.RemoteConn`，通过 `ReadUpdate` 按顺序交付 `UpdateStart`、`UpdateReplay`、`UpdateReplayEnd`、`UpdateOutput`、`UpdateResize`。默认作为观察者，不自动回答 VT 查询、不执行 OSC 52 剪贴板策略，设 `AllowReplies: true` 开启；前导流失败时回调 `OnReplayError`，宿主可据此重连。示例 `examples/terminal -remote` 演示内存中的远端观察者。
- `(*pty.PTY).Signal(sig)` 向启动的子进程发信号；Windows 只支持 `os.Kill`，交互式 Ctrl+C 仍通过向 PTY 写入控制字节送达。
- 实验性 `(*ui.Context).TerminalFocus(id, fn)` 报告终端控件获得和失去焦点，控件消失时也会报告失焦，多个视图共用一个终端时可据此转移焦点上报。

### 变更

- 稳定层结构体新增了字段，使用无键结构体字面量的调用方需要迁移：`tango.Options` 新增 `StartAccessory`，`tango.AppEvent` 新增 `NotificationData`，`notify.Message` 新增 `Data`。无键写法（如 `notify.Message{"标题", "", "正文", false}`）会编译失败，改用带字段名的写法即可，如 `notify.Message{Title: "标题", Body: "正文"}`。实验层的 `terminal.Options`、`vt.Options`、`vt.Style`、`vt.Modes`、`vt.Snapshot`、`vt.Line`、`vt.SnapshotRow` 也新增了字段，同样需改用带字段名的写法。
- macOS Metal 渲染改为在后台线程获取下一个可绘制对象，UI 线程不再因等待 drawable 阻塞，减少窗口拖动、高刷新率下的掉帧和输入延迟。
- `ui/editor` 的正则功能改用内置的 `internal/regexp2`，Tango 的 `go.mod` 不再依赖 `github.com/dlclark/regexp2`，也不再带 `replace`。
- Windows 应用现在会链接 `github.com/Microsoft/go-winio`（MIT 许可，用于输入法宿主的命名管道）。分发 Windows 应用时请随附 `THIRD_PARTY_NOTICES` 中对应的许可声明。

### 修复

- 依赖 Tango 的模块在编译 `ui/editor` 时失败：编辑器调用的 `FindRunesMatchLength` 只存在于仓库内修改过的 regexp2 副本，而下游模块会忽略 Tango 的 `replace`。现在副本随模块发布，无需额外配置。
- 从 GitHub Release 下载的 `tan` 执行 `tan init` 时使用该发布版本作为项目的 Tango 依赖，不再落后一个版本。
- macOS 应用 `Info.plist` 中的 `LSBackgroundOnly` 和 `LSUIElement` 在启动时生效（前者优先）；此前 Tango 启动时总把应用设为普通前台应用，覆盖了这两个键。
- Windows 上前一个实例尚未完全退出、WebView2 返回忙碌（`ERROR_BUSY`、共享或锁冲突）时，窗口会在约 5 秒内自动重试启动 WebView2，仍失败则弹出带「重试」「关闭」的对话框，不再留下空白窗口。选「关闭」只关闭该窗口，是否退出应用按 `QuitOnLastClose` 的设置处理。退出应用时会一并关闭 WebView2 浏览器进程。
- Windows 通知区域气泡在部分系统上被资源管理器拒绝显示，现改用系统信息图标发送。

## [0.4.0] - 2026-11-27

### 新增

- `tan init` 生成的项目自带面向 AI 编程助手的应用开发技能 `.agents/skills/tango/`（Agent Skills 格式，Codex、Cursor、Gemini CLI 会自动读取；Claude Code 需要在对话里让它读这个目录）。技能列出常见需求对应的包和函数、从 Wails/Electron 习惯到 Tango 写法的对照、编译通过但行为不对的陷阱、用 `tan mcp` 验证应用的流程，并附自绘界面和 WebView 两个可编译示例。技能取自项目 `go.mod` 依赖的 Tango 版本，安装时把版本写进 `SKILL.md` 的 `metadata.tango-version`。
- 新命令 `tan skills update [-C dir]`：为已有项目安装或更新这份技能，升级 Tango 后运行即可。`.agents/skills/tango/` 由 tan 管理，会被整体替换；同目录下的其他技能不受影响。
- `tan mcp` 新增 `tango_web_key`：向 WebView 窗口发送按键和组合键（语法与 `tango_ui_key` 相同），效果等同真实键盘，匹配的原生菜单快捷键优先处理（例如 `CmdOrCtrl+S` 触发保存菜单项），其余按键送进页面；不移动鼠标、不切换前台应用。支持 macOS、Windows（WebView2）和 Linux（WebKitGTK），仅开发构建可用。

### 修复

- `tan init` 生成项目的 Go 依赖与 `@tangoui/runtime` 版本保持一致，都取自 tan 自己依赖的 Tango 版本；此前前端模板固定写 `^0.2.1`，与 Go 端的版本不匹配。
- `tan init -local` 在本地仓库的前端运行时缺少或过期构建产物时自动构建，`replace` 路径含空格时加引号，生成的前端项目可直接 `npm run build`。
- 前端模板的 Vite 开发服务器固定监听 `127.0.0.1`，端口被占用时报错，不再悄悄改到 IPv6 地址启动。
- `tan.json` 的 `name` 不含 ASCII 字母或数字时，错误信息说明原因（可执行文件名由它生成）。
- 启用 cgo 的 Windows 发布构建（例如 `CC="zig cc"`）也使用 GUI 子系统，运行时不再多开一个控制台窗口。

### 文档

- `sys/notify` 与通知指南补充 macOS 排障：放在临时目录（如 `/tmp`）里的 `.app` 会被系统拒绝通知授权，移到 `~/Applications` 后再试。
- `sys/menu` 的 setter 写明修改后需调用 `Menu.Update`；`EditMenu` 等标准菜单组应直接挂在菜单栏顶层（`m.Role(menu.EditMenu)`），放进自建子菜单会多一层。
- `ipc` 包文档说明在绑定方法里用 `ConnFrom` 取得调用的窗口；`ui` 包文档补充 `Context.WakeAt`、`Runner.Post` 的用法，视觉基线更正为 Ant Design 6.7。
- `WebDialogRequest`、`WebDialogResponse` 的字段可在 `go doc` 中查看。
- 仓库根目录的 `AGENTS.md` 注明只适用于 Tango 框架本身的贡献者。

## [0.3.0] - 2026-11-25

### 新增

- `input.KeyEvent` 新增 `HID`（USB HID 键盘页用法码，覆盖 ANSI、ISO、JIS 全键盘）和 `Native`（平台原始键码：macOS keyCode、Windows 扫描码、Linux XKB 键码），`input.Pointer` 新增 `Time`（系统事件时间）；macOS、Windows、Linux 后端都会填写，零值表示未知。远程桌面这类按物理键位转发键盘的应用不再受 `Key` 枚举范围限制。
- `Key` 没有名字但有 HID 用法码的键（F13–F24、ISO 键盘左 Shift 旁的键、JIS 的英数/かな/¥ 等）现在会以 `KeyUnknown` 上报，按下和松开成对；此前这些键被丢弃。按 `Key` 匹配的现有代码不受影响。
- `Context.PointerEvents()` 返回本帧按到达顺序的全部指针事件，`Pointer()` 只给出帧末位置。
- `uihost.NativeHost` 把应用自己创建的原生视图（macOS `NSView`、Windows 子窗口、Linux GTK 控件）嵌入自绘布局，每帧随盒子移动、缩放和裁剪，可选让鼠标穿透到下面的界面（`PassInput`）；用于硬件解码视频、远程桌面画面等必须由系统直接合成的内容。应用在 `Create` 里创建视图，在 `Release` 里销毁。实验性接口。

### 修复

- `Tabs` 的下划线只在选中标签改变后滑动。选中项没变、只是标签位置变化（窗口缩放、拉伸标签重新排布、切回页面时侧栏宽度稳定下来）时直接画到位，不再连续 300 ms 按刷新率重绘，切回页面的首帧不必排在它后面。与 Ant Design 的 CSS 过渡相比，重新排布时少了这段滑动。

## [0.2.1] - 2026-11-24

### 修复

- macOS 自绘窗口只在画布获得焦点、成为当前输入客户端时才通知输入法刷新候选框坐标，失焦期间开启的文本输入在获得焦点时补发。后台窗口首次聚焦文本框不再同步等待输入系统（约 4 ms）。
- 自绘窗口的自动化在动作后等待语义树更新时改为接收通知，不再每 15 ms 轮询，`tan mcp` 与端到端测试中每个动作不再多等最多一个轮询间隔。
- `ButtonGroup` 现在也会接入直接放在组内、以按钮为触发器的 `Dropdown`，Element 的分裂按钮（主按钮加下拉箭头）共用分隔线，只保留外侧圆角。

## [0.2.0] - 2026-11-23

### 新增

- `MarkdownW.Virtual()` 为有界预览启用按块虚拟滚动，保留块高度、链接身份与任务编号。
- `MarkdownW` 支持只读任务复选框，并可覆盖标题底线、引用和代码块边框、代码复制按钮、字号及内容宽度。
- `MarkdownW.CodeLanguage` 可隐藏代码围栏的语言标签并保留语法高亮，`CodeBackground` 可设置代码块底色。
- `MarkdownW.CodeHeader` 与 `CodeBlockW.HeaderStyle` 可设置代码头部分隔线、内边距、等宽标签和文字复制按钮。Markdown 另可设置正文与代码行高、列表间距和标记、图片最大尺寸。
- `MarkdownW.HeadingBlock` 可按标题 ID 查询块索引，虚拟预览可用 `ScrollToHeading` 和 `ScrollToBlock` 定位。
- `CodeBlockW` 缓存软换行段的字节索引，支持全文搜索、活动匹配高亮和按字节偏移定位。
- `CodeBlockW.TextID()` 返回内部只读文本框的焦点 ID，供快捷键路由和关闭查找后的焦点恢复使用。
- `CodeBlockW.SearchLimit` 可限制保留的结果数，`SearchMatchCount` 可直接读计数和截断标记。软换行采用 ASCII 等距索引并按可见段提取查找高亮。
- `SplitterPanelW` 支持受控像素尺寸、折叠状态及变化回调，`SplitterW.PixelSizes()` 返回当前分栏尺寸。
- `SplitterPanelW.AlwaysShowCollapse(true)` 让分隔条在非悬停时也显示折叠按钮。
- `SplitterPanelW.CollapseOffsets` 可偏移展开和折叠状态的按钮，`SplitterW.KeyboardStep` 支持按相邻窗格总尺寸比例调整键盘步长。
- `ModalW.Header` 支持自定义可见标题栏，并保留对话框的可访问名称、关闭及全屏操作。
- `ui/editor` 新增 `HoverOffset`、`OffsetAnchor` 和 `MountContent`，支持为悬停、诊断和快速修复挂载文档位置浮层。`ViewW.Suggest` 提供键盘导航、滚动补全列表和可选详情，`DecorationOptions.Squiggle` 绘制诊断波浪线。
- `ui/editor` 可设置行号列最少位数、行装饰宽度、独立断点槽、折叠图标淡入淡出、字体、行高和光标宽度。`ViewW.MountFind` 可在编辑器右上角挂载应用的查找替换面板。
- `theme.DialogMask(color)` 为 Modal、Confirm 和 Drawer 配置遮罩颜色和透明度，支持局部主题覆盖。
- `theme.ElementPlusControls()` 为 Element 主题启用 2.14.8 的控件细节，包括表单圆角与字号、标签间距、浮层及固定宽度滚动条。滚动条样式可通过 `theme.Components.Scrollbar` 覆盖。
- Element Plus 控件选项对齐 Radio 行高与换行、Segmented 三档尺寸和禁用色、Checkbox 和 Switch 的行盒及键盘焦点轮廓。
- Element Plus 控件选项对齐 Popover、Dropdown、Tooltip 和 Select 的弹层锚点与箭头，并更新 Dialog 和 Drawer 的标题区与间距。
- Element Plus 控件选项更新选择控件、弹层和遮罩的状态动效，并尊重系统减少动效设置。
- Tabs 支持自定义水平项高度、活动项字重和指示线粗细。编辑器支持独立断点槽点击回调。CodeBlock 可查询上一帧首个可见折行的源码字节位置，Element Plus 控件选项同时限制长行无障碍文本的大小。
- Input 支持程序化全选。InputNumber 可报告 Enter 提交，Context 可查询可见控件上的中键按下。Modal 与 Drawer 可为遮罩启用背景模糊，Segmented 可覆盖选中项边框和键盘焦点颜色。
- Splitter 可配置像素键盘步长及独立的相邻 pane 最小份额上限，编辑器可停在末行与底部留白。
- `ContextMenuOptions.Width` 可指定根菜单的逻辑像素宽度，边缘换向使用同一宽度。
- 点位上下文菜单支持 `MenuItem.Radio`，绘制勾选并向辅助技术报告单选菜单项及其选中状态。
- `ScrollBox.PaintedOffset` 和 `MaxOffset` 返回已绘制的滚动偏移和可滚动范围。
- `uihost.Options.OnFirstPresent` 在画布首次成功提交后回调，提供呈现调用返回时间。macOS Metal 可异步提供该帧的实际上屏时间。
- `(*tango.Surface).LastActivityAt()` 返回窗口最近观测到的输入时间，包含自绘画布和嵌入的 WebView。窗口隐藏时也可从任意 goroutine 读取。
- 桌面的 `uihost.Attach` 画布和 `tan dev` 热重载的 `uihost.Open` 窗口可嵌入 `uihost.WebView`。子视图随画布布局裁剪，支持浮层遮盖和键盘焦点。见 [内嵌 WebView](docs/specs/webview-embed.md)。
- 内嵌 WebView 支持关联主框架导航与原生布局提交的脚本结果、PNG 截图、点击、键入和滚动。

- WebView 支持延迟选择下载目标、查询与关闭支持的平台检查器，以及普通网页模式和命名的隔离数据 profile。

- WebView 可延迟回复脚本对话框和文件选择，并可接管保留 opener 的原生子窗口。

- WebView 支持主框架导航 ID、加载阶段、实时 URL 和标题，以及原生前进后退。见 [WebView 文档](docs/webview.md)。

- 代码编辑器新增 `OnDocumentChange`、`CompletionAnchor` 和 `CompletionKeys`，供应用构建随输入更新的键盘补全列表。`OverlayOptions.AnchorRect` 可将弹层定位在光标。`State.SetInlayHints` 渲染参与折行的行内提示，gutter 支持点击回调和文档行查询。

- `DropZoneW.TakeDrop` 一次性交付文件路径和 UI 逻辑坐标，`editor.ViewW.OffsetAtPoint` 将落点映射到 UTF-8 源码偏移。`MarkdownW.ResolveImage` 统一处理行内、引用式和 HTML 图片，传入替代文字和 HTML 尺寸。`editor.ViewW.OnPasteImage` 可处理图片剪贴板，macOS 原生编辑菜单会为支持图片粘贴的编辑器启用「粘贴」。

- `uihost.ShortcutWithContext` 为自绘窗口提供可透传的快捷键回调，可读取输入法组合状态、文本焦点、按键重复和物理释放。支持多段组合键和双击修饰键。
- 终端实例设置与交互：`ui/terminal` 支持字体家族和字号、光标形状和闪烁（可由 DECSCUSR 覆盖）、独立选区前景、可选预测回显、系统与快捷键粘贴确认、选区和逻辑行查询，以及跨软换行的 URL 和路径命中。
- 自绘窗口支持通过 `ui.RunnerOptions.UIScale` 和 `(*ui.Runner).SetUIScale` 设置缩放。布局、绘制、输入命中、浮层、IME、原生子视图定位和无障碍坐标使用同一缩放比例。`theme.Theme.FontFamily` 接受按顺序回退的字体家族列表，自绘组件和 `(*ui.Context).TextStyle` 用它测量和排版文本。
- 实验性 API `(*ui.Runner).Post(fn)` 将后台任务投递到窗口的 UI 线程，按顺序更新页面状态并请求一帧。常规 `uihost.Open`、`uihost.Attach` 和 `tan dev` 窗口的 UI 线程是应用主线程。macOS 独立 UI 线程仅用于内部验证，默认开启留待 Task 11 通过验收后单独审查。见 [迁移说明](docs/release.md#迁移说明)。
- 自动化内部验证路径新增错误码 `busy`，表示 5 秒内未收到独立 UI 线程上的结果。动作可能已排队，收到该错误后先检查界面状态。见 [自动化文档](docs/automation.md)。
- `tan mcp`：给 AI 代理用的 MCP 服务器，提供项目工具和运行中应用的界面工具（语义树、动作、输入、截图、WebView 选择器），应用在后台启动，见 [docs/mcp.md](docs/mcp.md)。
- `ProTable`、`EditableProTable`、`CellEditorTable`、`RowEditorTable` 新增 opt-in 虚拟滚动：`ScrollY(px)` 固定表体高度、只构建视口内的行，`Virtual()` 表明意图（透传 `Table`），`ProTable` 另有 `RowHeight`；行高默认跟随密度。正在编辑的行即使滚出视口也保持构建（草稿、焦点和 Tab 顺序不丢），开始编辑、焦点移入、在其中输入和校验失败时自动滚到该行。不设 `ScrollY` 时行为不变；普通 `Table` 的 `ScrollY` 行为也不变。
- `List`、`ProList`、`Conversations` 新增 opt-in 虚拟滚动：`Height(px)` 固定视口高度，再加 `Virtual()` 只构建视口内的项（默认形态不变）。`List` 另有 `ItemHeight`、`EstimatedItemHeight`、`RowKey`、`ScrollToKey`、`Range`，`ProList` 透传 `EstimatedItemHeight`，`Conversations` 有 `ScrollToKey`，键盘上下移动跨越窗口时自动滚动。
- `Tree` 新增 `DataVersion(v int)`：只在同时设了 `Height` 时生效，缓存父节点表、`Filter` 可见集合、展平后的可见行和勾选状态，每帧开销跟随视口而不是节点总数。节点字段（标题等）始终实时读取；同一切片内原地增删子节点、改键、改动影响 `Filter` 匹配的标题，或原地修改子节点的 `Disabled` / `DisableCheckbox`（勾选状态含父节点的全选 / 半选也被缓存）时，需要改变 `DataVersion`（或换新切片）。不调用 `DataVersion` 时行为和开销与之前完全相同。
- 下拉 / 弹层选项列表在超过 100 项时只构建可见行（与 `Select` 相同）：`AutoComplete`、`Mentions`、`Command`、`Cascader`、`CascaderPanel`；新增三态逃生口 `Virtual(on bool)`（不调用为自动，`true` 强制开，`false` 强制关）和 `DataVersion(v int)`（与 `Select.DataVersion` 相同）：虚拟形态按选项切片（身份与长度）缓存匹配结果和列表宽度，原地修改同一切片里选项的 `Label` 等字段而长度不变时，需要改变 `DataVersion`（或换一个新切片），下一帧才会重新匹配和测宽。`Sender` 的 @ / 建议列表和 `Cascader` 的搜索结果超过 100 项时同样自动窗口化，它们没有 `Virtual(bool)` 开关（每帧重新匹配和测宽）。
- `ui/editor/highlight`（实验性）：新增 `(*Highlighter).HighlightViewFor`，后台协程还在远处补着色时不在帧内重复着色，`View` 改用它（大文件刚打开时每次按键的着色耗时约从 4.1 ms 降到 1.0 ms）。
- `ui/editor/highlight`（实验性）：新增 `(*Highlighter).SetLineSummary`、`(*Highlighter).LineSummary` 与 `LineSummaryFunc`：着色时顺带为每行记一份摘要，行保持最终结果期间可直接读取。编辑器用它记录各行括号，括号树建树不再重新分词（2 万行 TypeScript 建树约从 6.6 µs/行降到 0.2 µs/行，打开大文件或大段粘贴后括号着色和配对更快出现）。
- `ui/editor/highlight`（实验性）：新增 `(*Highlighter).BackgroundBehind`，报告后台协程在跑且某行尚未着色完成。编辑器的括号匹配在这种情况下不再在帧内同步着色去追，交给后台补完后再显示配对（粘贴大段内容后那一帧约少 1–2 ms，配对晚一两帧出现；括号跳转等命令照旧当场完成）。
- 终端搜索：`ui/terminal` 的 `ViewW.Search(query, caseSensitive)` 在历史滚动区和当前屏幕中查找，滚动到命中处并用选区颜色高亮当前命中（Cmd+C 可直接复制）；`SearchStep(±1)` 前后跳转（循环），`SearchInfo` 返回命中数和当前位置，`ClearSearch` 结束搜索。底层为 `vt.Screen.Search`，返回 `[]vt.Match`（稳定行号与列范围，宽字符按单元格计）。
- `tan.json` 新增 `"cgo": true`：`tan build`、`tan package`、`tan dev`（含热重载）以 `CGO_ENABLED=1` 编译，供链接 C 库（duckdb 等）或带 cgo 文件的应用使用；默认仍是 `CGO_ENABLED=0`，桌面后端走 purego、交叉编译不需要 C 工具链。开启后交叉编译需要在环境里提供目标平台的 `CC`。
- `ui.RunnerOptions.Content`（实验性）：用 `ui.ContentData` 标明窗口主要展示自行变化的数据（表格、网格、行情、列表、仪表盘）。Apple Silicon macOS 上这类窗口收到键盘输入也不升级 Metal，一直保留原生图层的内存优势，只在连续六帧绘制超过 8 ms 或连续六帧整窗软件回退时单向升级；默认是 `ui.ContentGeneral`。Intel Mac 默认用 Metal，不受影响。渲染器规则见下方“变更”。`TANGO_RENDERER` 和 `RunnerOptions.Renderer` 优先。
- `ui/paint`（实验性）：新增 `(*CPU).RenderRegionInto(dst, ops, region, scale)`，区域与 `dst` 边界相同时清零并复用 `dst`，结果与 `RenderRegion` 一致；每帧重绘同一区域时不再每次新分配位图。
- 实验性 `macoslite` 包：独立的 macOS 原生轻量窗口宿主，只用 purego 调 AppKit/CoreGraphics/CoreText，不加载 WebView、`ui.Runner` 或 GPU 渲染器；提供窗口生命周期、鼠标键盘事件、`Canvas` 填充/圆角矩形/CoreText 文本。参考窗口 `examples/macoslite-counter` 空闲 physical footprint 约 26 MiB，测量脚本 `scripts/macoslite-memory.sh`。
- macOS 新增 `TANGO_LAUNCH_BACKGROUND=1`（常量 `automation.EnvLaunchBackground`）：应用启动时不激活，窗口显示在其他应用窗口之后，相当于 `open -g`。`automation.Launch` 默认设置它，端到端测试不再抢用户焦点、也不遮挡别的窗口；需要前台时在 `Options.Env` 里设为 `0`。
- `Appearance.AllSpaces`：窗口出现在每个桌面空间。macOS 上会出现在所有 Space，包括全屏应用旁边；Linux 上是粘滞窗口；Windows 没有对应 API，忽略这个字段。

- `@tangoui/runtime` 的 `ErrorCode` 加入 `busy`（更新器在已有检查或下载进行时返回）。

- macOS 自绘 UI 新增可选 `TANGO_TEXT_ENGINE=coretext` 轻量文字路径（只在 `-tags tango_gotext` 的 go-text 构建里有效，默认 macOS 构建已全部使用 CoreText，见“变更”）：无换行短文本使用 CoreText glyph-run 与系统字体回退，复杂排版自动继续使用 go-text/HarfBuzz。

- 自绘窗口支持可选 `TANGO_RENDERER=auto`：小窗口先用 CPU，放大、内容复杂或持续高频刷新后单向升级 GPU；保持默认 GPU 优先和显式 Renderer 优先级不变。系统字体链可由 `text.TrimFontCaches()` 丢弃，平台低内存通知也会触发回收；仍被页面或编辑器持有的字体继续有效，macOS 原生字体句柄在最后一个拥有者不可达后释放（见 `docs/dev-builds.md`）。

- **实验性编译 profile**：`tan.json` 可配置 `features: ["webview", "canvas"]`，`tan build/package -features webview,canvas` 可覆盖；默认 `all` 保持兼容。Darwin profile 对缺少的 WebView/canvas 能力返回 `ErrUnsupported`；Windows/Linux 非 `all` profile 本阶段明确拒绝。最小样本测量显示当前 Go 链接器已自动裁掉大部分未用后端代码，因此 profile 暂不宣传为体积优化，见 [体积报告](docs/package-size-optimization.md)。

- **主题重建优化**：Alias 和动态主色重建不再重复创建完整图标映射和组件派生，公开主题 API 与 token 结果不变；运行时构造分配和耗时下降，安装后体积收益未显著测出。

- **IDE 工作台组件**（均为实验性 API）：
  - `Dock` 停靠分屏：可嵌套分割树、标签拖到组边缘拆分 / 中间合并（带落点预览）、分割条调整、组最大化，布局模型 `DockLayout` 可 JSON 保存与恢复；`Tabs` 新增 `Draggable` 拖拽排序与 `OnTearOff` 拖出窗口回调（示例 `examples/dock-demo`）。
  - `StatusBar` 状态栏、`TitleBar` 自绘标题栏与 `WindowControls` 窗口按钮（经新接口 `ui.WindowFrame` 控制真实窗口与拖动）、`NotificationCenter` 通知中心、`HotkeyInput` 快捷键录制框。
  - AI 对话组件：`Bubble` / `BubbleList`（流式打字、虚拟化、贴底跟随）、`Sender`（附件、@ 与 / 建议、发送 / 停止、输入法安全）、`ThoughtChain`、`ToolCall`、`Approval`、`Conversations`、`Prompts`。
  - 查看器：`CodeBlock` 只读代码块、`LogView` / `LogBuffer`（百万行、ANSI 颜色、级别过滤、搜索、跟随）、`JSONView`（懒加载值树、分组、复制值 / 路径、搜索）；代码高亮钩子 `SetCodeHighlighter`，`ui/codehl` 用编辑器语法实现，`Markdown` 代码块随之着色（新增 `Markdown.Highlighter`、`Markdown.Color`）。
  - `ui/graph`：关系图画布 `Diagram`（节点、连线、平移缩放、框选、小地图、分层自动布局）、ER 图 `ER`、Git 提交图 `GitGraph`（泳道布局 + 虚拟列表）。
  - `uihost.WebView` / `ui.NativeView`：在自绘布局里嵌入原生 WebView 区域，跟随布局与裁剪，被自绘浮层遮挡时冻结成截图；macOS 实机验证，Windows / Linux 未实机验证（示例 `examples/webview-embed`）。
  - `ui/editor/diff`：行级与字符级 diff 算法（对齐 Monaco 0.56 的结果，含移动块检测、未改动区域与差异导航），Diff 视图待后续。
- **IPC 双向流**（`ipc`、`@tangoui/runtime`）：流改为全双工，两个方向都能传 JSON 帧和字节帧，任一端都可以打开。
  - Go：`Router.HandleDuplex` 注册双向处理函数（类型 `ipc.DuplexFunc`）；`*ipc.Stream` 新增 `WriteBytes`、`Receive`（返回新类型 `ipc.Message`：`Binary`、`Bytes`、`JSON`）、`ReceiveBytes`、`ReceiveJSON`、`CloseSend`（半关闭）、`ReadWriter`（`io.ReadWriteCloser` 视图，可直接 `io.Copy`）；`Router.Open`、`Router.Call` 让同进程的 Go 代码（自绘界面）不经过页面直接使用同一批服务；`Router.SetStreamWindow` 设置 Go 的接收窗口；新增常量 `ProtoVersion`、`DefaultWindowBytes`、`FrameOverhead`、`MaxFrameBytes` 和错误码 `CodeTransport`（快速通道上丢帧时使用，见下）。
  - JS：`TangoStream` 新增 `accepted`、`send`、`sendBytes`、`end`、`bufferedAmount` 和 Web Streams 视图 `readable`/`writable`，迭代时字节帧产出 `Uint8Array`；新增 WebSocket 风格的 `socket()` / `TangoSocket`（`close()` 写完排队的消息后发 `close`，随即以 1000 关闭，不等 Go）；新增常量 `PROTO_VERSION`、`DEFAULT_WINDOW_BYTES`、`FRAME_OVERHEAD`、`MAX_FRAME_BYTES`。
  - 示例与基准：`examples/duplex`（回显、文件上传、小终端、`-panel` 进程内 Go 面板、`-bench` 基准），基线数据见 [docs/ipc-bench.md](docs/ipc-bench.md)。
- **IPC 快速通道（公共设施）**：流的字节帧可以走挨着消息通道的二进制旁路，不做 JSON 和 base64；JSON 帧、控制消息和握手仍走消息通道，语义不变。macOS 默认开启 `up:post`，Android 默认开启 `down:android` 和 `up:android`，iOS 默认开启 `up:post`。
  - Go：`App.OnBinary` 注册上行包处理函数，应用接线 `app.OnBinary(func(s *tango.Surface, gen uint64, p []byte) { r.HandleBinarySession(s, gen, p) })`；`ipc.BinaryConn` 和 `ipc.SessionBinaryConn`（`*tango.Surface` 实现，后者把发送和上行投递绑定到页面世代）、`Router.HandleBinarySession`（`OnBinary` 用它，带授权时的世代）、`Router.HandleBinary`（只给不复用页面的简单 `BinaryConn`；对 `SessionBinaryConn` 丢包并记一次 `slog.Warn`）、`ipc.GapTimeout`；一个 surface 只接一个 `Router`；`Options.DisableFastLanes` 和环境变量 `TANGO_IPC_LANES=0` 关闭快速通道；开发构建里 `TANGO_IPC_LANE_FAULT=<通道名>:<N>` 让某条通道在 N 个数据包后故障（空包不计，比如 `up:post` 的启动探测），用来测通道中途坏掉。
  - 开启条件：注册了 `OnBinary`、页面来自资源来源（直接从开发服务器加载的页面没有快速通道）、后端报告了能力、没有被关闭。
  - 丢帧：某帧缺了 5 秒仍没到的流以 `transport` 错误失败（两端都看到）。
  - JS：`lanes()` 返回当前用的通道（`{down, up}`，没有时为 `"fallback"`）；新增常量 `GAP_TIMEOUT_MS` 和 `createClient` 的第二个参数 `ClientOptions`（`gapTimeoutMs`）；内置 `down:poll` / `up:post` 通道模块；`ErrorCode` 补上 `transport`。
  - 示例：`hello`、`runtime-demo`、`showcase`、`duplex` 接上 `OnBinary`；`examples/duplex -bench` 的 `lane` 字段改为 `lanes()` 的值（`{"down":…,"up":…}`）。
- **macOS 和 iOS 默认开启 `up:post`**：WKWebView 后端接入 `up:post`（上行字节帧经 `tango://` POST，ArrayBuffer 请求体）。macOS 上传 64 MiB 吞吐约为消息通道的 2.73 倍（[docs/ipc-bench.md](docs/ipc-bench.md)）。下行默认仍走消息通道（macOS 可开 `down:poll`，见下一条）。环境变量 `TANGO_IPC_LANES_DARWIN`（窗口/页面创建时读一次；取值去掉首尾空白、不区分大小写；所有取值在任何构建都生效）：

  | 取值 | macOS | iOS |
  |---|---|---|
  | 未设置、空、未列出的值 | `up:post`（默认） | `up:post`（默认） |
  | `1`、`all` | `down:poll` + `up:post` | `up:post` |
  | `up` | `up:post` | `up:post` |
  | `down` | `down:poll`（排查用） | `up:post` |
  | `0`、`false`、`off` | 关闭 | 关闭 |

  iOS 上除了明确的关闭值，其他取值都是 `up:post`。

  `TANGO_IPC_LANES=0` 和 `Options.DisableFastLanes` 在两个平台上都始终优先关闭。iOS 真机验证上传吞吐为兜底的 3.08 倍；页面重载后恢复快速通道和故障回退均通过。
  - CSP：`up:post` 启动时先 POST 一个空包，收到 204 才算就绪。页面的 CSP 若不允许 `connect-src` 到资源来源（例如 `connect-src https://api.example.com`，或不含 `'self'` 的 `default-src`），这次探测被拒，通道不开启，字节帧照常走消息通道，不报错；想用快速通道就在 `connect-src` 里允许 `'self'`。
  - 已知限制：iframe 拿不到通道令牌（macOS 实测：不透明来源和同源 frame 的通道请求全部被拒；iOS 未单独测；同源 frame 能访问 `parent.tango`，那是应用代码）；WebKit 的 `tango://` 请求不带 `Origin`，后端用主文档的来源补上，所以应用页面里嵌的跨源 iframe 发往资源来源的请求能通过资源 CSRF 检查（原有行为；通道请求仍受每世代令牌保护），不要在资源页面里嵌不可信的 frame；WebKit 不交付 Blob 请求体；iOS 已完成真机验收；通道中途坏掉的场景在 iOS 模拟器上由 `scripts/smoke.sh ios-lanefault` 自动测试（Android 为 `android-lanefault`）。见 [docs/mobile.md](docs/mobile.md)。
- **macOS 下行轮询通道 `down:poll`（默认关闭，`TANGO_IPC_LANES_DARWIN=1` 开启）**：核心的下行传输整体换成轮询。页面始终挂一个 `GET tango://app/__tango/lane/poll`，Go 有消息时用一批消息结束这次响应，页面立即再发下一个；`Surface.Send` 的每条消息（ipc 的 JSON 帧和控制消息、调用回复、jsapi 事件、只用 `__tango.onMessage` 的应用收的消息）和 ipc 的字节帧（原始字节，不做 base64）都按同一个序号序列走它，不再每条消息占一次主线程、调一次 `evaluateJavaScript`。轮询失败、页面 1 s 不来取（例如在后台）或通道空闲只有小消息时，消息带序号改走 `Eval`，页面按序号交付，顺序不变。开启条件：页面来自资源来源、没有关闭快速通道；不要求注册 `OnBinary`。macOS 实测（[docs/ipc-bench.md](docs/ipc-bench.md)）：下行 64 KiB 帧 306 → 1017 MB/s，1 KiB 小帧 4.5 万 → 50 万帧/s，2.3 KB JSON 3.4 万 → 11 万帧/s，64 B 往返平均慢 9%；64 KiB 和小帧仍低于 Wails v3.1.0（受 1 MiB 流控窗口限制），没达到默认开启的门槛。关闭 `down:poll` 时，消息下行走带序号的 `Eval` 路径（合批、与导航赛跑时丢弃，见「变更」），`Surface.Eval` 直接调用 `evaluateJavaScript`。
- `Surface.Send` 只在消息真的要走主线程时才检查调用方是不是主 goroutine（这个检查每次约 10 µs）。
- **页面通告流接收窗口**：runtime-js 的 `hello` 带 `win`（页面每流的接收窗口，1 MiB），`down:poll` 就绪后再发 `{"tango":"win","win":4194304}` 把窗口提到 4 MiB；Go 用它作为朝这个页面的发送窗口（新流用新值，已开的流只升不降）。没有 `win`（旧 runtime-js）或不合法时按 `ipc.DefaultWindowBytes`，超过新常量 `ipc.MaxPeerWindowBytes`（64 MiB）按 64 MiB；新增常量 `ipc.MinWindowBytes`（4096）。旧 Go 忽略这两处，照旧按 1 MiB 发。
- runtime-js 读走四分之一窗口（原来是一半）就归还信用。
- `ipc.OrderedBinaryConn`（`ipc.BinaryConn` 的可选扩展，`*tango.Surface` 实现）：`SendBinaryOrdered` 报告接受包的下行通道是否与消息通道同序、同可靠；是的话（`down:poll`）Go 不再为这帧发 `boundary` 控制消息，小帧下行时页面要处理的条目减半。其他下行通道照发；线路格式不变。

- **Android 默认开启快速通道**：`down:android` / `up:android`，两个方向的流字节帧都以 `ArrayBuffer` 走页面的 `WebMessageListener` 通道（上行 `postMessage(ArrayBuffer)`，下行 `JavaScriptReplyProxy.postMessage(byte[])`），不做 JSON 和 base64，没有最小帧大小。需要 WebView 116 及以上（更旧的 WebView 或退回 `JavascriptInterface` 时照旧走消息通道）。模拟器上 64 KiB 帧吞吐上行约为消息通道的 6.1 倍、下行约 4.4 倍，64 B 帧分批 p99 约为 0.16 倍；64 B 帧分批 p50 慢约 24%（[docs/ipc-bench.md](docs/ipc-bench.md)）。环境变量 `TANGO_IPC_LANES_ANDROID`（每个页面创建时读一次）为 `0`、`false`、`off` 时关闭，未设置或其他值为开启；`TANGO_IPC_LANES=0` 和 `Options.DisableFastLanes` 始终优先关闭。应用没法从外部拿到环境变量，要关闭就在创建第一个页面之前 `os.Setenv("TANGO_IPC_LANES_ANDROID", "0")`。每个包带页面 token 和通道世代，旧页面的包两个方向都进不了新页面；Go 拒收上行包时页面立即改走消息通道；子框架的消息一律丢弃。`@tangoui/runtime` 内置对应的通道模块。只在模拟器上测过，没有真机数据；见 [docs/mobile.md](docs/mobile.md)。
  - 自测：`examples/duplex-ios` 改名为 `examples/duplex-mobile`，同一份自测也在 Android 模拟器上跑（`scripts/smoke.sh android-selftest`、`android-lanefault`）。Android 测试钩子构建（`-tags tango_selftest`，可调试 APK）读启动参数 `TANGO_TEST_ENV`（`am start … --esa TANGO_TEST_ENV TANGO_A=1,TANGO_B=2`）和 `TANGO_ANDROID_NO_ARRAYBUFFER`，见 [docs/dev-builds.md](docs/dev-builds.md)。
  - 内部接口（`internal/platform`，不影响应用）：平台通道的包带世代：`BinaryLane.SendLanePacket(gen, p)`、`LaneHost.OnLanePacket(id, origin, gen, p) bool`（返回是否投递），`lane.State.AllowUpGen` 取代 `AllowUpSession`，平台上行的空包不计入故障注入计数。
- **终端视图**（`ui/terminal`）：`terminal.View` 把 `Terminal` 画成可交互的自绘终端（选择、滚动、链接 `OnOpenLink`、`OptionAsMeta`、`FontSize`）；配色 `Scheme` 和内置的 `SchemeDark`、`SchemeLight`、`SchemeDracula`、`SchemeSolarizedDark`、`SchemeSolarizedLight`，`ResolveColor` 把 `vt.Color` 解析成主题色；`vt.Screen.Evicted` 报告被挤出回滚区的行数。
- 示例 `examples/terminal`：本地 shell 的终端窗口（`-shell`、`-scheme`、`-font-size`、`-renderer`），无伪终端的平台（iOS、Android）自动改用回显连接，`-replay` 回放录制的输出；手机上视图留在安全区内、软键盘上方。`e2e_test.go` 是 M1 的实机验收（macOS），报告见 [docs/specs/terminal-m1-report.md](docs/specs/terminal-m1-report.md)。
- `ui/theme`：组件令牌 `TerminalToken`（`Components.Terminal`、`CompTerminal`），默认取 xterm.js 的 ANSI 调色板；HighContrast 会把对比度不够的调色板颜色调亮，对比度检查支持数组字段。
- `ui`：`Context.ClaimEscape`：获得键盘焦点的组件（例如终端）在构建时声明后，键盘 Esc 交给它，而不是关闭浮层；Android 系统返回键不受影响，照常关闭浮层。
- `ui/input`：`KeyBack`，Android 系统返回键的 `Code`（`Key` 仍是 `KeyEscape`，所以已有的 Esc 处理照常工作；返回键的抬起不会送给占用了 Esc 的组件）。
- `ui`：`ConfigProvider.Defaults` 覆盖所有组件，按组件名和属性名设置默认值（新增 `Button.AutoInsertSpace` 及一批可通过 `Defaults` 设置的属性，见 `api/go/ui.txt`）。
- **shadcn/ui v4 主题**：`theme.ShadcnOptions.Color` 叠加 v4 的 17 个彩色主题（`theme.ShadcnColors`：amber、blue、cyan……yellow），覆盖主色、次要色、图表色和侧栏主色；`theme.ShadcnBases` 增加 v4 的 mauve、olive、mist、taupe。
- `theme.ParseOKLCH` / `theme.OKLCH`：解析和转换 CSS `oklch()` 颜色（支持百分比亮度、`none` 色相和 `/ alpha`，色域外分量裁剪）；`theme.ParseColor` 也接受 `oklch()`。
- `internal/cmd/shadcngen`：从 shadcn/ui 的 `apps/v4/registry/themes.ts` 和 Tailwind CSS v4 的 `theme.css` 生成 `ui/theme/shadcn_data.go`。
- **默认更新界面** `service/updater/updateui`（实验性）：`updateui.Start(app, u, …)` 一行接上现成的更新窗口：后台定时检查、更新说明、下载进度（补丁优先）、立即重启或下次启动时安装、跳过此版本；`CheckNow` 给"检查更新…"菜单用。WebView 与自绘应用都能用，跟随主题与语言。见 [docs/updates.md](docs/updates.md#默认更新界面updateui)，示例 `examples/update-demo`。
- `tango.SurfaceOptions.Auxiliary`：辅助窗口（更新窗口、工具面板等）不算作"最后一个窗口"，`QuitOnLastClose` 下最后一个普通窗口关闭时应用照常退出，辅助窗口随之关闭，关掉辅助窗口本身不会让应用退出；零值保持原行为。见 [生命周期](site/guide/concepts/lifecycle.md)。
- **组件规范对齐 第 1 批：基础和表单输入**（均为实验性 API；逐组件对照记录见 [docs/specs/align/](docs/specs/align/) 的 `1-basic.md`、`1-input.md`、`1-select.md`、`1-datetime.md`）：
  - 基础与布局：Button `IconPlacement`（antd v6 iconPlacement，Defaults `iconPlacement`）、`LoadingIcon`、`LoadingDelay`；Link `UnderlineMode`（Defaults `underline`）、`Icon`、`Type`；Divider `Vertical`、`TitlePlacement`、`Variant`、`Size`（Defaults `titlePlacement`、`variant`、`size`、`vertical`、`orientation`）；Space `Orientation`、`Separator`（`Split` 弃用）、Flex `Orientation`；GridRow `VGutterAt`；Segmented `ItemRender`（自定义每项内容）、`Tooltips`、`Orientation`；Toggle / ToggleGroup `Variant`，ToggleGroup `Spacing`；Rate `Small/Large`、`Keyboard`、`Tooltips`、`CharacterFunc`、`Colors`、`Thresholds`、`VoidColor`、`Icons`、`ScoreFormat`；令牌 `ButtonToken.AutoInsertSpace`、`DividerToken.TextFontSize/MarginBlockSM/MarginBlockMD`、`TypographyToken.LinkFontWeight/LinkUnderline/LinkHoverUnderline`、`RateToken.StarSizeSM/StarSizeLG/HeightSM/HeightLG`。
  - 输入与表单：InputNumber `Mode("input"|"spinner")`（antd 6，Defaults `mode`）、`Controls`、`ReadOnly`、`Keyboard`、`StepStrictly`、`UpDisabled/DownDisabled`；OTP `Separator`、`SeparatorFunc`、`Variant`、`ReadOnly`；Search `Variant`；Input `VisibilityToggle`；TextArea `Variant`、`ReadOnly`；Compact `Size`、`Orientation`；Form `RequiredMarkOptional`（文案 `Locale.Form.Optional`）；RadioGroup `Vertical`、`Orientation`、`Block`；Switch `ActionIcons`；Slider `Reverse`、`Included`、`Keyboard`、`ChangeComplete`；Upload `ShowUploadList`；令牌 `InputNumber.SideHandleWidth*`、`InputNumber.HideControlsInactive`、`Input.TextAreaMinHeight`、`Form.LabelOptionalColor`、`Radio.DotHoverColor/DotInnerColor`、`Slider.HandleActiveOutlineWidth`。Defaults 的 `variant`：OTP、Search 回落到 `Input` 键，TextArea 只读 `TextArea` 键（同 antd）。
  - 选择器：Select `Placement`、`LabelRender`、`NotFoundContent`、`OpenChanged`（Defaults `variant`、`placement`）；MultiSelect `Placement`、`NotFoundContent`、`OpenChanged`、`MaxTagPlaceholder`、`MaxTagTextLength`；VirtualSelect、AutoComplete、Cascader、TreeSelect `Placement`、`NotFoundContent`（Cascader、TreeSelect 另有 `MaxTagPlaceholder`，Cascader `Separator`）；Mentions `Split`、`Placement`；InputTag `Trigger`；Transfer `Actions`（antd 6 actions；`Operations` 弃用）、`TargetOrder`、`ShowSelectAll`。shadcn NativeSelect、Combobox 对应已有的 `Select`（`Searchable`）/ `MultiSelect` / `AutoComplete`，不新增入口。
  - 日期时间与颜色：DatePicker 系列 `MinDate`、`MaxDate`、`ShowWeek`、`ShowNow`；日期、时间、颜色选择器 `Placement`（Defaults `placement`）；RangePicker / TimeRangePicker `Order`、`Separator`；TimePicker `NeedConfirm`；DateTimePicker `DefaultTime`；TimeSelect `IncludeEndTime`；ColorPicker / ColorPickerPanel `DisabledFormat`；令牌 `DatePickerToken.NavDisabledOpacity/NavDisabledColor`。
- **组件规范对齐 第 2 批：数据展示和表格**（均为实验性 API；逐组件对照记录见 [docs/specs/align/](docs/specs/align/) 的 `2-table-look.md`、`2-table-api.md`、`2-data.md`、`2-display.md`、`2-media.md`）：
  - 表格：`TableColumn.SortDirections`、`DefaultFilter`、`FilterResetToDefault`；Table `SortDirections`、`ShowSorterTooltip`、`PreserveSelectedRowKeys`、`CheckLinked`、`SelectionColumnWidth`、`SelectionFixed`、`ExpandRowByClick`、`HideExpandColumn`、`DefaultExpandAllRows`、`HideHeader`、`HeaderHeight`（EP TableV2）、`Title`、`Footer`、`PaginationPlacement`（`PageTopStart`…`PageBottomEnd`、`PageNone`）、`PaginationConfig`、`CurrentRowKey`/`CurrentChanged`、`ShowSummary`（文案 `Locale.Table.SumText`）、`ShowOverflowTooltip`、`ScrollToFirstRowOnChange`，Shift+点击按段勾选；Defaults `Table` 新键 `checkStrictly`、`preserveSelectedRowKeys`、`expandRowByClick`、`defaultExpandAllRows`、`showExpandColumn`、`showHeader`、`showSorterTooltip`、`indentSize`、`scrollToFirstRowOnChange`、`highlightCurrentRow`、`showOverflowTooltip`、`showSummary`；约 35 个 `TableToken` 外观令牌（排序、筛选、展开图标、选择列、底角、页脚区、滚动滑块、EP TableV2 行高等）。
  - 树、列表、卡片、折叠：Collapse `ExpandIconPlacement`（`IconEnd`/`IconStart` 弃用）、`Collapsible`（含 `CollapseItem.Collapsible`）、`ExpandIcon`、`BeforeCollapse`；Card `Variant`（`Borderless` 弃用）、Defaults `Card.type: "inner"`；Descriptions `DescItem.Filled`、`DescItem.Spans`；List `ItemLayout("vertical")`、`ItemExtra`、`PaginationPosition`、`PaginationAlign`；Tree `Selectable`、`Disabled`、`DefaultExpandAll`、`Accordion`、`CheckOnClick`、`CheckOnClickLeaf`、`SwitcherIcon`、`FilterMethod`、`AllowDrag`、`AllowDrop`、`EmptyText`；VirtualTree `Accordion`、`CheckOnClickLeaf`、`EmptyText`；对应 Defaults 键与 Collapse/Card/Descriptions/List/Tree 令牌。
  - 标签、徽标与状态：Tag `Variant("filled"|"solid"|"outlined")`（`Borderless` 弃用）、`Disabled`、`CloseIcon`、`Round`、Ant 预设色名、shadcn Badge 变体 `ghost`/`link`；`CheckableTagGroup`；Badge `Hidden`、`Title`；Avatar `Small`、`Large`、`Shape`、`Gap`，AvatarGroup `MaxPopover`；Statistic `GroupSeparator`、`DecimalSeparator`、`Formatter`；Empty `Title`；Skeleton `AvatarSize`、`TitleWidth`、`ParagraphWidth`、`Count`；Progress `GapPlacement`、`PercentPosition`、`RailColor`（`TrailColor` 弃用）、`ColorFunc`、`StepsGap`；Tooltip `Open`、`OpenChanged`、`Disabled`；Popover `MouseEnterDelay`、`MouseLeaveDelay`、`Arrow`；对应令牌（`AvatarToken.TextAutoScale` 等）。
  - 标签页、时间线与媒体：Tabs `TabPlacement`、`Indicator`、`TabBarGutter`、`Stretch`、`BeforeLeave`、`TabClicked`、`Variant("line")`（shadcn）、`AddIcon`/`RemoveIcon`/`MoreIcon`，`Tabs(c, nil, items)` 允许 nil；Timeline `Orientation`、`Variant`、`TitleSpan`、Mode `"alternate-reverse"`，`TimelineItem.Title`（`Label` 弃用）、`Placement`、`Loading`、`Center`；Image 预览 `OpenPreview`、`PreviewSrc`、`MinScale`/`MaxScale`/`ScaleStep`、`Movable`、`MaskClosable`、`Infinite`、`ShowProgress`、`CloseOnEscape`；Carousel `DotPlacement`（`DotPosition` 弃用）、`DotOutside`、`DotDuration`、`PauseOnHover`、`CardScale`、`Trigger`；Calendar `ValidRange`、`ShowWeek`、`ControllerType`、`Formatter`；QRCode `BoostLevel`、`MarginSize`；Watermark `MarkSize`、`FontStyle`；Masonry `LayoutChanged`；对应 Defaults 键与令牌。
  - Link 自己的颜色令牌 `TypographyToken.LinkTextColor/LinkTextHoverColor/LinkTextActiveColor`（零值回落到 `LinkColor*`）。
  - 第 2 批复审新增的实验层令牌：`TimelineToken.DotOutlined`、`BusyTailDashed`；`TagToken.PlainColor`、`PlainBorderColor`；`ProgressToken.ShowInfo`；`TableToken.SelectionBorderedExtra`、`SorterTooltip`。

- **组件规范对齐 第 4 批：Pro Components v3**（新独立组件及 Pro 类型扩展均为实验性；稳定类型上的新增成员仍按白名单承诺）：
  - 表格：`CellEditorTable`、`RowEditorTable` 复用 EditableProTable 编辑状态，支持保存、取消、同步/异步校验；`TableDropdown`、`ListToolBar`（ProTable 复用工具栏）；`ProEnum.Disabled`。
  - 布局：`ProBreadcrumb`、`PageLoading`、`TopNavHeader`；结构化 `RouteInfo.BreadcrumbItems`、`ProLayoutConfig.NavTheme/FixedHeader`，ProList 受控/默认展开选项。
  - 表单：ProFormCaptcha 对应已有 `ValueCaptcha` + `ProField.Captcha`（手机号校验、自定义倒计时文案/回调）；ProFormSegmented 对应已有 `ValueSegmented` + `ProField.Segmented`（禁用选项、自定义内容）；不重复新增同义构造函数。
  - 卡片：ProCard `BoxShadow`；ProDescriptions `ColumnAt/Columns`；StatisticCard 布局和独立 `ProStatistic`、`StatisticCardDivider`、`StatisticCardOperation`；CheckCard/Group 非受控值、嵌套组、自定义内容和操作。
  - gallery：登录、查询列表、基础表单、详情、结果、设置抽屉六种完整 Pro v6 页面组合，全部使用真实 Tango API 和本地示例数据。复核旧 28 项的结果与尚缺能力见 `docs/specs/align/4-*.md`，不再将其解释为全部 v3 API 已完整。

- Linux 支持可选的 IPC 快速通道 `down:poll` 和 `up:post`。两条通道默认关闭，`TANGO_IPC_LANES_LINUX=1` 可开启。

### 变更

- 编辑器行号宽度按 Monaco 的取整规则计算，默认装饰区收至 10 px。当前行边框在高对比主题下为 1 px，括号匹配边框贴合完整字符行盒。
- 编辑器批量插入长文本提交中的普通字符段。换行、自动闭合、选区替换和需要逐键处理的自动缩进仍使用原来的键入规则。
- 自动换行的 CodeBlock 在填充布局中使用分配到的高度作为滚动视口，跨多个滚动容器时仅绘制当前可见的行。
- `tan dev` 里的窗口实现了 `ui.UIPoster`：其他 goroutine 调用 `Runner.Post` 时投递到主线程运行，不再在调用者的 goroutine 上直接运行。
- `tan.json` 允许应用自定义顶层字段；`tan` 忽略这些字段，仍严格校验内置配置对象。
- Windows 在支持 SharedBuffer 的 WebView2 上默认开启 `down:shm` 和 `up:shm`。设 `TANGO_IPC_LANES_WINDOWS=0` 可回到消息通道。
- macOS Metal 局部重绘按脏区筛选绘制实例，减少多光标编辑等场景中重复提交的实例。
- 自绘渲染器对整设备像素放置、每个像素恰好对应一个纹素的图片只读取一次纹素（如编辑器小地图条带），减少 Catmull–Rom 滤波开销。
- 编辑器保留触控板的连续滚动位置，将绘制和命中测试对齐到设备像素，让 GPU 在小数位移时复用上帧像素，只重绘新露出和内容有变化的区域。

- **macOS 自绘文字默认改用 CoreText**：`ui/text` 的整形（CTLine）、断行（CFStringTokenizer）、双向文字、字体回退和光栅化都交给 CoreText，`text.RegisterFont` 的字体也由 CoreText 读取；macOS（非 iOS）构建不再链接 `github.com/go-text/typesetting`。构建标签 `tango_gotext` 恢复以前的 go-text 引擎（go-text 整形加 CoreText 光栅化、`TANGO_TEXT_ENGINE` 和 `text.UseSystemEngine` 开关、纯 Go 金样图测试）。其他平台和 iOS 不变。行为差异：默认 macOS 构建忽略 `TANGO_TEXT_ENGINE`，`text.UseSystemEngine(false)` 不关掉 CoreText（返回 `true`），`text.Engine()` 总是 `"coretext"`；换行位置（中文禁则、URL、数字串）、字距和回退字体跟随系统，可能与 Windows/Linux 不同。体积：最小自绘样本（darwin/arm64，`-trimpath -ldflags='-s -w'`）可执行文件 10,520,354 → 8,544,834 B（见 [体积报告](docs/package-size-optimization.md)）。性能（2026-11-18，Apple M4，同一会话交替测量，go-text → CoreText）：编辑器无窗口打字、滚动、打开文件全部在 1 帧以内（Markdown 每帧一页滚动 p99 12.25 → 12.69 ms）；应用进程 CPU counter +0、quotes −1.5、list +0.9、grid +1.8 个百分点，内存 −4.9…−8.3 MB，首帧 −51…+2 ms，帧间隔 P99 差 ±0.03 ms 以内；编辑器输入延迟打字 32.6 → 33.0 ms，三光标 35.7 → 32.4 ms。编辑器行缓存新增精确快速路径：中英混排等宽行逐字符排版，字体表证明不受上下文影响、CoreText 探针实测字形与宽度，结果与通用路径逐字形一致。已知限制：日语（`ja`）含 CJK 的行仍走通用路径（CoreText 的日文排版按相邻字符调整间距）；数字和等宽快速路径的探针在全局排版锁内执行。

- macOS Apple Silicon 上的自绘窗口不论大小、不论 `Content` 取值都默认用原生 Core Animation 图层：大型窗口（面积超过 100,000 逻辑像素）由 Metal 改为原生图层，与小窗口一致。数据窗口（`Content: ui.ContentData`）一直留在原生图层，只在连续六帧绘制超过 8 ms 或连续六帧整窗软件回退时单向升级 Metal。普通窗口（默认 `ui.ContentGeneral`）在第一次收到键盘输入（按下非修饰键、提交文字、输入法组字）后，下一帧单向升级 Metal，满足上面两个条件之一时也会升级；这一条对原本就默认用原生图层的小窗口同样生效，所以小窗口打字之后内存会上升到 Metal 的水平。实测列表/行情窗口在原生图层上内存降低 63–71%（list 39 对 135 MB，quotes 54 对 147 MB），800×600 数据网格约 69 MB（mygo 107 MB）。原生图层的输入到画面延迟比 Metal 慢约 2 帧（编辑器打字 78.8 对 47.2 ms、三光标 87.6 对 47.2 ms、滚动约 80 对 46 ms），普通窗口打字后改用 Metal，输入延迟和固定用 Metal 相当：2026-11-18 在 Apple M4 上用 1920×944 的编辑器夹具实测（CGEvent 输入、ScreenCaptureKit 窗口采样，默认设置对 `TANGO_RENDERER=gpu`，同一会话内 AB/BA/AB 交替）：打字 100 键，从第 2 键起中位数 32.5 对 31.9 ms（p95 48.3 对 48.9）；三光标 30 次 32.7 对 31.8 ms（p95 45.5 对 45.2）；第一次按键（切换到 Metal 的那一帧）一次性多约 30–90 ms（默认 75–134 ms，gpu 41–46 ms）；只滚动不打字的普通窗口和所有数据窗口仍按原生图层的延迟运行。原生图层起不来的窗口改用 Metal。Intel Mac 默认仍用 Metal。需要固定 Metal 时设 `TANGO_RENDERER=gpu`，固定原生图层时设 `native`（见 `docs/dev-builds.md`）。

- **删除 `down:scheme`**：单个长流式响应的下行通道（`GET /__tango/lane/down`）和 runtime-js 的对应模块删除，由 `down:poll` 取代；它在 Apple 上本来就因 WebKit 扣住大块突发而停用，其他平台没有接入。`TANGO_IPC_LANE_FAULT=down:scheme:N` 改为 `down:poll:N`（把带第 N+1 个字节包的轮询响应截断）。
- **`TANGO_IPC_LANES_DARWIN` 新取值**（macOS）：`up`、`down` 只开其一（排查用）；`1` 和 `all` 都表示 `down:poll` + `up:post`。**`all` 含义改变**：以前只在开发构建里开实验性的 `down:scheme`、生产构建等同默认，现在在任何构建里都开 `down:poll` + `up:post`。iOS 上 `all` 与 `1` 相同（`up:post`），也不再依赖自测构建。
- **`Surface.Eval` 与 `Send` 对任意 goroutine 都保序**：页面加载完成后，`Send` 的消息按序号进下行序列；`Eval` 只在当前页面开启了 `down:poll` 时进同一序列，作为栅栏，页面把它之前的消息交付完才执行（多一次页面到 Go 的往返，约 0.06 ms；通道空闲时直接走 `Eval`，没有这笔开销）。没开 `down:poll` 的页面（含默认配置的 macOS 和 Linux）`Eval` 不带序号，仍是一次普通的 `evaluateJavaScript`，与 `Send` 经同一个出队队列按调用顺序交给页面。所以"与 `Send` 保序"的承诺对任意 goroutine 都成立。主线程上调用 `Send`/`Eval` 且走 `Eval` 路径时，返回前已经交给页面（与以前一致）。
- **与页面导航赛跑的跨 goroutine `Send`、`Eval` 会被丢弃**：页面加载完成后，其他 goroutine 的 `Send` 和 `Eval` 现在调用时就进入当前页面世代的下行队列（以前先投递到主线程，执行时才看页面状态）。页面开始导航（用户点链接、重新加载，`SurfaceNavigating`；或 `Navigate`）时当前世代结束，已排队但还没交给页面的消息和脚本随之丢弃。以前这样的消息如果在导航开始后才轮到主线程执行，会暂存起来交给新页面，脚本则在新页面里执行；现在都不会。导航开始之后调用的 `Send` 照旧暂存，新页面加载完成后交付；这期间调用的 `Eval` 照旧在主线程上对当时的页面执行。需要新页面收到的消息或执行的脚本，在新页面加载后（例如 `Surface.OnLoaded` 的回调里）再发。
- **macOS 自绘 UI 减少默认字体常驻开销**：同一可变系统字体的各字重共用一份解析后的字体数据，只各自保留字形缓存和变体坐标；HVAR 字宽变体的专用化改为字体 Face 被整形超过 64 次才做（整形结果不变）。等宽行缓存的快路径改用按 Face 和坐标做缓存键的整形器，各字重仍按自己的坐标整形。
- **组件规范对齐 第 4 批：默认值和交互直接改为 Pro v3 规范**（逐项来源和测试见 `docs/specs/align/4-*.md`）：
  - Ant ProCard 默认无边框 → outlined（所有主题未显式设置时 bordered=true）；显式 Borderless、ghost、split 子卡仍无边框。依据 Pro v3 Card/index.js variant 默认 outlined。已有 `TestShad2dProCardAntUnchanged` 保留半径断言并新增 outlined 期望，未删用例。
  - ProSkeleton statistic 默认固定 4 → 2；遵循 Pro v3 浏览器实际行为，而不是 lookup 表表面上的 2/4/6。显式 Statistic(n) 和 Defaults statistic 保持优先。
  - 基础 Descriptions / ProDescriptions 默认固定 3 列 → xs 1、sm 2、md 起 3 列（Tango 无 xxxl）。窄宽度下布局行数会增加；显式 Column / Defaults 数字仍保持指定列数。
  - ProSkeleton descriptions 原固定 4 个总表格行且忽略 List → 默认 4 正文行 + 表头；List(n) 指定正文行，List(0) 隐藏分隔线/表格；描述项列数固定 3 → xs 1、其余 2，表格另有 flex-3 尾列。
  - ProSkeleton list 页 List(0) 原连 toolbar 一起隐藏 → 只隐藏 rows；Toolbar(false) 独立隐藏工具栏。已有 `TestPro2ProSkeleton` 的“全空”调用增加 Toolbar(false)，不删除原用例。
  - StatisticCardGroup 默认 SplitVertical → 无 split、body padding 0（Pro v3 Group 的真实定义，TestStatisticCardGroupDefaults）。旧用法要分隔线可显式 `.Split(SplitVertical)`。
  - StatisticCard 未赋值时显示空字符串 → 显示 0（antd/statistic/Statistic.js `value = 0`，TestStatisticCardDefaultValue）。
  - StatisticCard.Value 的数字格式化由 FormatNumber（四舍五入）→ statisticFormat（按 antd 截断精度），需要自定义格式可用 ValueText。
  - 移除 StatisticCard / CheckCard 内部按设计语言分支：所有主题标题用 Pro 的正文色、footer 保持 Pro 分隔线、CheckCard 保持 Pro 角标；字号、颜色、内外边距继续来自令牌。
  - StatisticCard 标题色 `TextSecondary` → `Text`（Pro v3 `pro/card/components/Statistic/style.js`）。
  - StatisticCard 趋势：数值随趋势染红/绿（原只染三角）；三角 12×8 → 7×9（同上 `&-trend-icon`）。
  - StatisticCard `Desc` 小指标：横排换行 → 竖排间距 4；字号 14 → 12（fontSizeSM）；标题次要色 → 正文色，值正文色 → 次要色；三角移到值前（同上 `& &-layout-inline`、`& + &`）。
  - StatisticCard tip 图标与标题间距 6 → 4；状态点列宽 12 → 14；`Description` 上边距 8 → 0。
  - StatisticCard 左右图表间距 24 → 16 且顶对齐（原垂直居中）；底部图表下方增加 8（`pro/card/components/StatisticCard/style.js` `&-chart`）。
  - StatisticCard footer 上外边距 16 → 8（同上 `&-footer` marginXS）。
  - CheckCard 圆角 RadiusLG → Radius（`pro/card/components/CheckCard/style.js` `borderRadius`）。
  - CheckCard 内容内边距：随尺寸 12/16/20 四边 → 横 12、竖 16（`&-content`）。
  - CheckCard 选中角标 12×12 贴角 → 20×20、距顶/末端 2、带上末端圆角（`genCheckedAfterBase`）。
  - CheckCard 禁用背景 FillTertiary → BgContainerDisabled，禁用选中边框 Primary.BorderHover → Border，禁用头像透明度 0.25（`proCheckCardDisabled`）。
  - CheckCard Large 标题字号 FontSizeLG → FontSize，标题色 → TextHeading（`&-title`）。
  - CheckCard 头像：32/40/48 随尺寸、圆形 → 固定 48、方形；只有头像和标题时垂直居中（index.js `Avatar size=48 shape=square`、`-avatar-header`）。
  - CheckCard 封面内边距 8 → 4（`&-cover` paddingXXS）。
  - CheckCard loading：骨架 3 → 4 行、内边距 20；loading 时不响应点击；CheckCardGroup loading 时卡片不显示选中（Group.js、index.js）。
  - ModalForm/DrawerForm 默认宽度：基础Modal/Drawer默认 → 800（v3对应index.js）。
  - QueryFilter 列断点：560/900/1500 → 576/768/1600；窄屏折叠时0字段 → 至少1字段（v3 getSpanConfig/showLength）。
  - ModalForm/DrawerForm 默认首次打开/重开清空 → 保留值；新增 DestroyOnHidden(true) 显式清空（v3默认不销毁）。TestModalFormClosesAfterSubmit 末尾重开期望从空字符串改为 x，与本行为修正对应；未删用例。
  - ProForm 默认提交按钮顺序 submit/reset → reset/submit（Submitter/index.js）。
  - ProLayout/DefaultProSettings：默认深侧栏→light，fixedHeader true→false（`layout/defaultSettings.js`）。需要深侧栏请显式 `NavTheme:"dark"`。
  - GridContent：Fixed上限1200→1152；在side/mix不再收窄（源码 `GridContent/style.js` 而非过时1200注释）；独立显式Fixed/MaxWidth保留。
  - PageContainer loading改用PageLoading（原minHeight200居中）；空页头不再占位，默认继承RouteContext的标题和面包屑；PageContainer存在时由其独占内容页头，避免top/mix重复自动标题与面包屑。
  - ProList 默认折叠→全展开；checkbox移动到expand图标前；content由标题右侧→下方；折叠同时隐藏description/content；grid卡片actions由body底部→header右侧。
  - SettingDrawer宽320→300；配色8→9补daybreak；切top自动Fixed，其他Fluid，mix强制light；top的fixed sider禁用。
  - TopNavHeader统一复用原普通header并消费新增独立Pro token：title18→16、logo/title间距12→6、logo行64→56、菜单padding6；Sider默认Ant208→256（mix215），基础Layout/Header/Sider默认令牌不改。shadcn top不再单独绘制shadBrandMark。
  - PageContainer Ant inline24→40、body block24→32、header top16→8/bottom16、children top24→0（无header时32）、背景surface→透明；FooterToolbar高56→min64；DefaultFooter gap40→8、margin top48/bottom24、inline16。以上均有Pro v3源码与共享token依据。
  - ProTable 全屏选项：默认显示 → 默认隐藏（pro/table/components/ToolBar/index.js 合并 options 时 fullScreen:false）；需要显示时调用 FullScreen(true)。主线程已为 a11y/i18n 原全屏用例显式开启保留测试覆盖。
  - ProTable toolbar：内部单独绘制 → 复用公开 ListToolBar；标题 Ant 原 Medium500 → Semibold600（ListToolBar style fontWeightStrong），组合增加8px统一间距；基础 Table 的外观/行为未改。
  - 密度菜单：鼠标打开时 hover tooltip 撤销可能导致首次键盘焦点丢失 → 初始焦点请求保持到菜单首次稳定绘制，且先回焦点再处理漫游键盘事件。
  - 基础 Table 内置筛选 Reset 修正：只改草稿并清搜索、面板不关闭，不立即 applyFilter；FilterResetToDefault 时，空草稿也允许恢复默认，草稿等于重置目标时 Reset 禁用。新增回归 `TestTableFilterResetOnlyDraftV3`（恢复默认和清空两分支）、`TestTableFilterResetRestoresDefaultFromEmptyDraft`。默认值不变，其余 Table 外观和行为不变。
  - 共享视觉令牌：ProCard small body 纵向内边距 8 → 12，hover 用三级阴影和透明边框（BoxShadow 卡片 hover 时阴影不变）；LoginForm 标识间距 12 → 16、标题字重 500 → 600、描述下间距 32 → 40。ProLayout / PageContainer / DefaultFooter / FooterToolbar 改读独立 Pro 令牌，基础 Layout / Header / Sider 外观不变。
  - FooterToolbar 默认改为固定在窗口或 Target 底部（Pro v3 position:fixed）；`Fixed(false)` 回到文档流，`Sticky()` 保留原到达底边才吸附的行为。App 的 maxCount 改走共享消息关闭流程，被挤掉的消息会触发 OnClose。

- **组件规范对齐 第 1 批：默认值和行为改为规范的样子**（依据见各对照记录；不加保留旧行为的开关）：
  - Button：Ant 主题两字中文按钮默认插入空格（「确定」→「确 定」，antd autoInsertSpace 默认 true；Element、shadcn 不插）。关掉用 `Defaults("Button", Props{"autoInsertSpace": false})` 或 `AutoInsertSpace(false)`；优先级：方法 > Defaults > 主题令牌。
  - Divider：`Orientation` 改为表示方向（horizontal / vertical，antd v6），旧的标题位置值仍可用；`"left"`/`"right"` 标题位置改为物理方向；Ant 带标题分割线字号 14 → 16、高 22 → 24，竖线高 14 → 12.6（0.9em）；shadcn 竖线撑满所在行。
  - Link：Element 主题字重 400 → 500，悬停显示下划线。
  - Layout：Footer 内容不再居中；Ant 亮色主题深色 Sider 触发器底色 #000c17 → #002140。
  - Rate：Ant 星星尺寸由 ControlHeight × 0.625 推导（默认仍 20，紧凑主题变小）。
  - Toggle：Small 内边距 8 → 6；ToggleGroup 默认间距 4 → 0（项相连，只圆外角）。
  - InputNumber：Ant 两侧 / spinner 按钮改为透明底、宽 37 / 29 / 39；Element 两侧按钮图标 14 → 13px；到达 Min/Max 的步进按钮禁用；Ant、shadcn 禁用或只读时不显示步进按钮（Element 保留）；只读时失焦不再改写值。
  - Radio：Ant 选中圆点 8 → 6，选中后悬停用 colorPrimaryHover，暗色内点改白色；Element 禁用选中点 8 → 4，暗色内点改白色。
  - Slider：Ant 悬停手柄描边 4 → 2.5，禁用轨道色改 colorBgContainerDisabled，光晕改为悬停 / 按下 / 聚焦时 6px，禁用时悬停不再放大；竖向 + Reverse 方向键与 rc-slider 一致；Element 禁用色改 TextQuaternary。
  - TextArea：默认 3 行 → 2 行；shadcn 最小高度 64。
  - Upload：`MaxCount(1)` 时新文件替换旧文件（原来到上限就拒绝）。
  - Select：值不在选项里时显示值本身（原来空白）；键盘移动跳过禁用选项；Select / MultiSelect / VirtualSelect `Loading(true)` 时箭头位置显示转圈（设了 `SuffixIcon` 时仍显示自定义图标）。
  - Transfer：新移入的键放在目标切片最前、右侧按目标切片顺序显示（antd；要 Element 的数据源顺序用 `TargetOrder("original")`）；Ant / shadcn 列表默认 200×240 → 180×200；Element 列表高 280 → 318。
  - 日期面板：Ant 日期面板行高 32 → 36（弹层高 28px），月 / 季 / 年面板行高 56 → 63，预设栏宽 110 → 120（shadcn 同）；“今天”/“此刻”在当前时刻不可选时显示为禁用；禁用的翻页箭头显示禁止光标。
- **组件规范对齐 第 2 批：默认值和行为改为规范的样子**（依据见各对照记录；不加保留旧行为的开关）：
  - 第 1 批复审修正：Element 主题 `Link` 默认用常规文字色、悬停变主色（EP `type="default"`）；所有选择器和日期 / 时间 / 颜色选择器的 Defaults `placement` 用同一个解析（`"top"` / `"bottom"` 为居中、大小写不敏感，Mentions 仍从起始边弹出）；`RadioGroup.Block()` 在纵向容器里只撑满宽度、不再撑满高度；Ant Radio 尺寸与 InputNumber spinner 按钮宽改为由令牌推导（默认值不变）；spinner 模式前缀位置按按钮实际宽度；Slider 拖动中被禁用不再补报 ChangeComplete。
  - 主题：Ant 亮色 `ShadowTertiary`（无边框 Card、Segmented 选中项等）.03/.02/.02 → .05/.03/.03（antd 6.7 boxShadowTertiary）。
  - Table：树形多选默认不再父子联动（antd `checkStrictly` 默认 true；联动用 `CheckLinked()`）；选择变化时丢掉数据里已不存在的键（保留用 `PreserveSelectedRowKeys()`）；展开列排在选择列之前；分页默认不显示总数、Small/Middle 表格用小号分页、没有数据时不显示分页；排序 / 筛选 / 翻页后有界表体滚回首行；`ShowSummary` 合计去掉尾零。ProTable / EditableProTable 仍显示总数，但跨服务端分页的勾选会在下次勾选变化时丢掉（与 pro-components 一致）。
  - Table 外观：Ant 选择列 48 → 32 且复选框居中（Element 选择格内边距 14）；Ant 带边框表格底角不圆；Ant 分组表头改为短分隔线、排序悬停箭头 .29 → .57、筛选按钮悬停圆角 4 → 6、筛选下拉圆角 8 → 6、展开图标 17 → 16、滚动滑块 6 → 8px；Ant 暗色行悬停 #262626 → #1d1d1d、表头图标 .25 → .29；Element 排序 caret 间距 3 → 2、筛选箭头 14px、筛选面板圆角 4 → 2、暗色斑马纹 #191919 → #1d1d1d、树形缩进 15 → 16、`Virtual()` 默认行高与表头高 50；shadcn 表头文字改 foreground、汇总行 muted/50 加粗、选中行 muted、外框 rounded-md、筛选圆角 8、无边框分组表头不画竖线。
  - Collapse：Ant 小 / 大尺寸与 ghost / borderless 内边距按 antd（小尺寸内容 8 → 12 等）；手风琴模式初始多个打开键只展开第一个；Element 箭头颜色同标题。
  - Card：Ant 无边框卡片默认带阴影，hoverable 悬停时描边变透明、阴影换成 boxShadowCard，inner 卡片内容内边距 24 → 16 24。
  - Descriptions：放不下的项截到本行剩余列（原来换行）；Ant 行距按尺寸 16/12/8、冒号前 2 后 8、bordered 标签色和边框色按 antd；Element 默认尺寸 large → default、颜色按 EP。ProDescriptions 随之变化。
  - List：条目两端对齐、小 / 大尺寸内边距、分隔线规则、bordered 列表分页移到框内、操作区间距 17 → 16、网格行距固定 16；Listy 分组标题颜色、底色按 antd，去掉下边线。
  - Tree / VirtualTree：Element 空树显示「暂无数据」；VirtualTree Element 缩进 18 → 16。
  - Tag：Ant 默认 filled（无边框）、底色 #fafafa → #f5f5f5，状态色 / 预设色标签去描边，无色 solid 用 colorBgSolid；shadcn Badge 改为 v4（rounded-full、font-medium、左右 7），暗色 destructive 底改为 destructive/60（白字对比 2.89 → ≥ 4.5）；CheckableTag Ant 未选中悬停加底色。
  - Badge：负数照常显示；Ant 多位数气泡左右内边距 6 → 8。Avatar：Ant 各尺寸文字 14、超宽文字按 gap 缩小（Element 不缩）、图标 18/24/14、方形圆角 4/6/8；shadcn 文字 muted-foreground；AvatarGroup「+N」不再用示例桃色。
  - Statistic：精度改为截断；NaN / ±Inf 正常显示。Empty：shadcn 内边距和间距按 v4。Skeleton：带头像或无标题时默认 2 行、头像 32 → 40、Ant 段落间距按 antd、`NoTitle()` 首行无上边距、方形头像修正。Progress：小号环形 80 → 60，NaN 按 0。
  - Tooltip / Popover：悬停延迟按主题（Ant 0.1 s / 0.1 s，Element 0 / 0.2 s）；Tooltip 与触发器的距离 Ant、Element 8 → 12；Popover 默认宽度 Element 150、shadcn 288（AvatarGroup 弹层仍自适应）。
  - Tabs：Ant Large 线条标签上下内边距 12 → 16、Small 卡片高 40 → 32、Large 卡片高 40 → 48；shadcn 暗色选中项 input/30 加描边；`*active` 不在 items 里（含空串）时回落到上次索引或第一个标签。Dock 的标签条不受影响。
  - Timeline：Ant 圆点描边 3 → 2；默认 mode `"left"` 改为同义的 `"start"`。Pending / Loading 的点线轴保持 antd 规则：不 `Reverse` 时是进入忙碌项的一段，`Reverse` 时是离开它的一段（横向同理，Element 不画点线）。
  - Image 预览：Ant 缩放范围 0.25–8 → 1–50、双击 ×2 → ×1.5、关闭按钮距角 32 → 12、按钮 42、工具栏颜色 .65 / .85、方向键到首尾不再循环（shadcn 同 Ant）；Element 缩放 0.2–7、每步 ×1.2、双击不缩放、「复位」切换适应 / 原始尺寸。
  - Carousel：Ant 箭头 28 → 16px、距边 16 → 8、透明度 .6 → .4、到头隐藏，指示点透明度 .3 → .2；Element 悬停指示点即切换；`Current` 越界夹到范围内。
  - 第 2 批复审修正：
    - Timeline：`Pending` / `Loading` 的点线段改回 antd 方向。上一版把方向写反了，普通 `Pending` 的点线尾巴变成了实线。
    - Tag：c04a878 让 Element 的 plain 状态色标签、Ant success / warning 和部分预设色的 plain 标签变成了正文色，现在恢复为类型色；无色 plain 标签改读新令牌 `TagToken.PlainColor` / `PlainBorderColor`（Ant 正文色、Element 主色、shadcn foreground），不再读 `DefaultColor` / `BorderColor`，对这两个令牌的覆盖不再作用于 plain 标签。`Color("blue-inverse")` 这类 antd 反色名改为实心预设色（原先是灰色）；只有 `Variant` 方法能改掉它，`Defaults("Tag", …)` 的 `variant` 不行（与 antd 优先级一致）。
    - Table：选择列宽规则变了。shadcn 选择列 48 → 32；带边框时只有 Ant 再加 16（令牌 `TableToken.SelectionBorderedExtra`），原先 shadcn 带边框也加。选择下拉箭头的预留宽度在所有主题下 18 → 16，Element 带 `Selections` 时列宽 66 → 64。带边框表格的 Title 只描上、左、右三条边，Footer 只描左、右、下三条边，不再出现 2px 线和 #fafafa 色线。Ant Footer 不论是否带边框，底角都改为圆角（`HeaderBorderRadius`）；有 Footer 时表体不再画圆底角。Element 展开列图标盒 17 → 16（读 `ExpandIconSize`）。Shift 区间勾选后的锚点改为这次点击的行。
    - List：分页放在上方时，末项也保留分隔线。
    - Tabs：拖拽激活标签时也经过 `BeforeLeave`。
    - Tabs：`Variant("line")` 不再按主题判断是否生效，改读新令牌 `TabsToken.SegmentedList`（shadcn true：默认是分段轨道，`line` 切成线条标签；Ant / Element false：默认就是线条标签，`line` 外观相同）。`TabBarGutter` 对所有类型生效：shadcn 分段 / 线条列表和 BorderCard 下原先被忽略（antd tabBarGutter）。Ant 默认外观不变。
    - Carousel：首帧遇到越界的 `Current` 时，直接显示夹值后的那一张，不再播一次动画。
    - Calendar：Element `ControllerType("select")` 的头部补上小号「今天」按钮。
    - Tree：禁用的树（`Disabled`、`ComponentDisabled`）不能再拖放；`DefaultExpandAll` 首帧不再让 `ExpandChanged()` 返回 true。VirtualTree 的 Ant / shadcn 缩进令牌在主题推导时取 `IndentSize`（数值不变；只覆盖 `Tree.IndentSize` 的组件令牌不会带动它）。
    - Descriptions：`DescriptionsToken.LabelColor` / `ContentColor` 现在只作用于无边框列表；带边框列表读新令牌 `BorderedLabelColor` / `BorderedContentColor`。只覆盖了 `LabelColor` 的旧代码，在带边框列表上不再生效。Element `LabelColor` 默认 TextSecondary → Text。
    - 主题默认值改由令牌给出（默认外观不变）：`TimelineToken.DotOutlined` / `BusyTailDashed`、`ProgressToken.ShowInfo`、`TableToken.SorterTooltip`。
    - 提示与状态：Alert 默认 `ShowIcon` 改为 false（Banner 仍显示，框架内部错误提示显式保留图标）；Spin/Loading 的 description、delay、percent、遮罩与 shadcn 尺寸按规范；Message 悬停暂停、Grouping 后执行 maxCount；Notification 的 actions、关闭按钮、role 与进度条令牌化；Result 副标题间距；Skeleton throttle 与 Empty 的插画默认改由主题令牌决定。
    - 浮层与对话框：Modal/Drawer/Popconfirm/Tour 的关闭按钮、间距、遮罩、焦点与目标交互按 antd/EP 对齐；Popover/Popconfirm 箭头与偏移改由令牌决定（Ant 有箭头 10 → 12）；shadcn Sheet 512–640 宽度断点和上下方向自适应高度暂不做。
  - 间接受影响的页面：PageContainer 页头（Descriptions、Tag）、ProLayout / GridContent 头像、Segmented 选中项、chat 气泡与 graph 节点（`ShadowTertiary`）、FooterToolbar 示例里的 Skeleton 等随上述组件变化。
  - QRCode：默认提升纠错级别（同一内容的码图会变）、边框色改 Split、无边框去掉内边距、空字符串不画码。Watermark：排布改为 antd 算法，图片标记随角度旋转、默认不透明度 .2 → 1。
- macOS：`KindPanel` 窗口不再出现在 Cmd+\` 窗口切换和“窗口”菜单里，与 Windows（工具窗口）和 Linux（跳过任务栏与切换器）一致。
- macOS：`AcceptFiles` 的 WebView 窗口在拖动经过时把悬停交给页面，页面会收到 `dragenter` / `dragover` / `dragleave`，与 Windows、Linux 一致，可以用来高亮放置区域。松手时文件仍交给 `OnFilesDropped`，页面收到的是 `dragleave`。
- **IPC 线协议升级到 v2，不兼容旧版 runtime-js**：握手带 `proto:2`，Go 拒绝其他版本（回 `runtime-js protocol mismatch` 并记 `slog.Warn`）。`@tangoui/runtime` 必须与 Go 模块同版本；自己实现协议的客户端需要按 `ipc` 包注释更新。流的背压从按条数改为按字节计的信用窗口（默认 1 MiB，每帧计负载 + 64 字节），`ack` 改为带归还字节数 `b`；单帧负载上限 16 MiB，超过时这次写入返回 `bad_args`。
- **macOS/iOS 的资源处理函数改在主线程之外运行**：`tango://` 协议处理器改为异步，`Options.Assets` 的处理函数每个请求在自己的 goroutine 里运行（请求可能并发处理），不再在主线程上同步执行。大文件、SSE 等大的或长时间不结束的响应不再卡住界面；WebKit 取消请求时 `r.Context()` 被取消，阻塞中的写入返回 `context.Canceled`。处理函数里若直接访问只能在主线程用的状态，改用 `app.Post` 投递到主线程或加锁；`tango.Await` 也可以，但它会一直阻塞到主线程执行完，这个请求的响应也跟着等（平台契约一直允许在任意线程调用处理函数）。
- **`Stream.Close` 语义改为优雅全关闭**：本方结束发送并不再接收，对方之后的写入返回 "stream closed by peer"。只想结束本方发送、继续读的用新增的 `CloseSend`。处理函数返回 nil 时 Router 发的就是这个 `close`。
- **shadcn 主题改为 shadcn/ui v4**（对照 `shadcn-ui/ui@e62c943` 与 `tailwindcss@4.3.5`，见 [docs/design-baseline.md](docs/design-baseline.md)）：颜色改用 v4 发布的 oklch 变量值；默认圆角从 8px（0.5rem）改为 10px（0.625rem），按钮和输入框随之为 8px、卡片 14px；暗色下的边框和输入框是半透明白色（`th.Shadcn.Border` 等保留半透明值，`CSSVars` 导出 `rgba()`，不透明的主题令牌按背景合成）；暗色侧栏主色为蓝色；`--destructive-foreground` 在 v4 中已删除，危险色上的文字固定为白色。`slate`、`gray` 两个底色 v4 已不再提供，作为旧名保留 v3 的颜色。要回到旧圆角可以传 `theme.ShadcnOptions{Radius: 8}`。

### 移除

- Go：`ipc.DefaultWindow`（按条数的窗口），由 `ipc.DefaultWindowBytes` 取代。
- JS：`WINDOW`、`ACK_EVERY` 导出，由 `DEFAULT_WINDOW_BYTES` 取代。

### 修复

- 修复虚拟 Markdown 和编辑器补全列表的滚动偏移被组件状态覆盖的问题。虚拟 Markdown 大幅滚动到文末时会随块高度测量对齐底部。
- `Dropdown`、右键菜单和菜单栏：弹层打开时从透明平滑淡入，不再先闪现一帧。
- Linux 的 `tango://` 响应现在保留 `Content-Type`，带 `X-Content-Type-Options: nosniff` 的外部脚本可以执行。
- Windows 上行共享环读包失败或核心拒收时会通知页面，后续上行帧自动回退到消息通道。
- `Notify.onClick`：在支持通知冷启动的平台上，页面订阅后能收到启动应用的那次通知点击，即使本轮没有发送新通知。
- `tan dev`：应用启动的交互式 shell（例如带 `-i` 读取登录 PATH）把终端前台抢走后退出时，Ctrl-C 不再失效；`tan dev` 发现前台进程组已不存在会把终端收回。
- `sys/pty` 与 Tango 终端：从 Finder、Dock 或其他应用（如 MinCode）启动、环境里没有 `LANG` 的应用，shell 在 C 语言环境下把输入的中文等 UTF-8 文字当成单个字节——命令行显示 `<00e4>` 之类的乱码、退格按字节删、回车执行被拆坏的命令。环境里 `LC_ALL`、`LC_CTYPE`、`LANG` 都没设时，macOS 和 Linux 上补 `LC_CTYPE=C.UTF-8`（没有 `C.UTF-8` 的旧版 macOS 补 `UTF-8`；不用 Terminal.app 那样的裸 `UTF-8`，因为 ssh 会把 `LC_*` 转发到 Linux 主机，那里不认这个名字）；已设置的语言环境保持不变，不改程序输出的语言。
- `tan dev` 热重载的自绘窗口：标题栏隐藏（`TitleBarHidden`）的 macOS 窗口保留系统红绿灯时，worker 端绘制的自绘标题栏不再在其上再画一组窗口按钮（热重载窗口实现 `ui.WindowFrame`，报告系统按钮与窗口状态）。
- 启动时打开的文件和链接不再偶发投递两次：同一文件（按解析软链后的路径比较）或链接在启动期间（`OnReady` 回调跑完之前）从命令行（`dispatchLaunchArgs`）和系统（macOS `application:openURLs:`）各到一次时，`OnOpenFiles` / `OnOpenURL` 只收到一次；启动之后再次打开同一文件或链接仍照常送达。
- macOS 自绘窗口：停顿之后的输入（打字、滚动、点击）不再等显示刷新的下一拍才出帧，而是在请求它的那一轮 run loop 里立即画；连续变化的帧仍由 CADisplayLink 控制节奏，两拍之间最多立即出一帧。真实窗口实测（1920×944 编辑器，Metal），修复前的中位延迟随窗口服务器的合成状态在约 48 ms 和约 61 ms 之间切换，两种状态下分别做了修复前后 AB/BA/AB 配对，都快了约一帧：约 48 ms 状态下打字 47.5 → 32.1 ms、三光标 54.0 → 32.7 ms、滚动 48.6 → 30.7 ms；约 61 ms 状态下打字 61.5 → 44.8 ms、三光标 61.7 → 43.5 ms、滚动 62.9 → 46.8 ms。
- `HotkeyInput`：录制期间窗口快捷键、原生菜单加速键及 Menubar 的 Alt/F10 不再抢走按键；确认、取消、失焦、禁用或移除后自动恢复，保持输入法关闭。`tan dev` 同步录制状态，热重载或 worker 退出后不会遗留快捷键拦截；系统保留键和 OS 级全局热键不在拦截范围内。
- WebView 菜单图标：`menu.popup` 的 base64 PNG 先用 `DecodeConfig` 校验，像素总数超过 4M 或格式异常时拒绝，避免声明超大尺寸导致解码分配爆炸。
- WebView 资产安全：Darwin 自定义 scheme 的请求体读取移出主线程并限制为 64 MiB；带有跨源 `Origin` 的资产请求（包括 GET/HEAD）在进入应用 handler 前拒绝。
- 日志 ANSI 解析：SGR 参数改为无分配游标解析，保留分号与冒号颜色语法；带颜色日志行的解析分配从 7 次降到 1 次，追加路径从 7 次降到 3 次。
- Metal 内存：大块上传和实例缓冲区在连续 120 个低用量已提交帧后按近期需求缩小或回收，周期性大上传保留容量；重建保留当前打包数据，失败时继续使用旧缓冲区。
- CPU 文字绘制：字形完全处于不透明裁剪区域时复用缓存蒙版，避免逐字形临时分配；百万行日志测试每帧分配次数约少 60%。本轮耗时区间重叠，不额外宣称 CPU 加速，见 [第二轮性能记录](docs/perf/2026-11-16-memory-logview-round2.md)。
- 自绘 UI 内存：未使用的渐变与临时补丁纹理改为按需分配，大块补丁纹理在连续 120 个已执行帧未使用后回收；CPU 图层弹出时释放对旧图像和蒙版的引用，避免窗口缩小后仍保留大图像。
- 日志视图 CPU：圆角裁剪蒙版复用每行非圆角区域的覆盖率计算，保留逐像素结果；百万行日志追加并绘制的同机三轮基准耗时中位数从 3.47 ms 降至 0.72 ms。测试口径与内存实测见 [性能记录](docs/perf/2026-11-16-memory-logview.md)。
- 编辑器换行定位：短行密集的 rope 叶子里先按换行数量二分跳过半段，再逐个查找；稀疏叶子与长行保留原路径，不增加内存或分配。固定工作量的 1000 光标 Enter 线程 CPU 点估计减少约 40%（负载约 10.7，不等同屏幕输入时延），见 [性能记录](docs/perf/2026-11-16-editor-main-round1.md) 第 6 节。
- 编辑器行读取：同叶子内的行只定位一次，避免重复遍历 rope 和扫描换行；不增加节点字段、常驻行索引或公共 API，跨叶长行保留原拷贝路径。同时完整清理小地图 token scratch 的容量，避免旧语法字符串被尾部引用保留。固定工作量的 1000 光标 Enter CPU 点估计减少约 12%，不等同屏幕输入时延，口径和验证见 [性能记录](docs/perf/2026-11-16-editor-main-round1.md)。
- 编辑器输入与滚动的临时分配减少：小地图复用 token 查询 scratch，字符位图不再分配临时格子数组，纯 RE2 长行不再预先构造回溯用 rune 索引；保留默认高亮、小地图与像素结果。实测 TS20k 输入/滚动的每帧 Go 分配字节分别减少约 26%/40%；整帧时延仍受 GPU/调度噪声影响，不宣称等比例提速，测量口径和剩余门槛见 [性能报告](docs/specs/2026-11-16-editor-input-scroll-perf-report.md)。
- 应用体积：自绘确认框、右键菜单、消息、通知改为首次使用时按窗口自动安装渲染器，让未使用的实现可被链接器裁掉，保留 API、固定层序与同帧显示。最小自绘样本应用有效载荷减少约 377–419 KiB；实际收益取决于功能使用情况。Linux tar.gz 改用最高 gzip 压缩级别；四样本下载包减少约 2.6%–6.3%。并非所有格式都变小，默认自绘模板 dmg 本轮增大约 25 KiB，完整口径与数据见 [体积优化实测](docs/package-size-optimization.md)。
- 补齐 `ui/text.ShapeInto` 已有公开符号的 API 快照（实现来自 `38d0c1b`，本轮不改签名）。

- 编辑器：短文档的重新缩进、去尾空格等语法相关命令，不再仅因线程调度停顿耗尽 4ms 墙钟预算就直接放弃；截止时间检查前允许一小段有界分词进展，仍保留总行数、字节数、长行截断和病态正则保护，不采用不完整分词结果执行危险编辑。
- Linux GL：仅装 EGL/Mesa/libepoxy、缺少 `libGL.so.1` 与 `libOpenGL.so.0` 时，GPU 初始化返回不可用错误，允许上层退回 CPU，不再被 libepoxy 的延迟加载直接终止进程。
- `tan dev`：控制连接的登记与 `Welcome` 发送在同一把锁下完成，避免刚握手成功时遗漏热加载完成的 `Swapped` 通知。
- `sys/pty`（Windows）：关闭 ConPTY 前先读完剩余输出，不再丢掉最后一段；文档说明 Windows 上的 EOF 行为。
- **水波图文字**：`chart.Liquid` 水位过半时，数值和标题的颜色按合成后的水色明暗选白色或深色，不再固定为白色（shadcn/ui v4 neutral 的 chart-1 是浅灰，白字看不清）。
- Android：资源响应不再带两个 `Content-Length`（以前是 `585, 585`，流式响应是 `0, 3145728`）。WebView 自己按响应体流的 `available()` 设置这个头，后端改为通过它报告处理函数的长度，不再另传头；HEAD 响应报告 GET 的长度。资源处理函数 panic 时返回 `tango: asset handler panic: <原因>`，与 macOS/iOS 一致（以前是 `tango: asset handler panicked`）。
- **FooterToolbar 吸底回退**：渲染器不支持背景模糊时，吸底工具栏改用不透明的 `BgContainer`，避免底部内容从工具栏后穿透；HighContrast 下也保持不透明。
- `Cascader`、`CascaderPanel` 根选项为空时忽略上下方向键，避免下标越界崩溃。
- `Affix.Changed()` 在固定和解除固定后的首次构建中各报告一次变化。
- `Menu.Accordion()` 用方向键和点击展开菜单时都只保留当前分支，嵌套菜单的父级保持展开。
- 可变行高的虚拟 `List` 原地重排行时沿用各 `RowKey` 的实测高度，修正滚动位置和 `ScrollToKey` 的定位。
- 带分组、远程搜索或自定义选项的 `Select` 和 `MultiSelect` 可通过 `Virtual(false)` 关闭窗口化。
- 定高 `Tree` 支持通过 `Defaults("Tree", Props{"virtual": false})` 关闭窗口化，保留滚轮和键盘滚动。
- `Select` 和 `TreeSelect` 的 `ListHeight` 同样适用于非虚拟下拉，短列表按内容高度显示。
- 漏斗图悬停提示按前一可见阶段计算转化率，前一阶段为 0 时省略转化率。

### 安全

- **快速通道的测试开关**：macOS 上流式探测路由（`TANGO_SCHEME_PROBE=1` 时的 `/__tango/probe/stream`）、协议处理器的通道计数器只编进开发构建（`-tags tango_dev`），生产构建忽略它们（`TANGO_IPC_LANES_DARWIN=all` 以前也属于这一类，现在是普通取值，见「变更」）。iOS 上这些钩子和更早就有的画布自测开关（`TANGO_CANVAS_IME_SELFTEST`、`TANGO_CANVAS_A11Y_SELFTEST`）只编进带 `-tags tango_dev` 或新标签 `-tags tango_selftest` 的构建：`tan build` 会去掉 `tango_dev` 但保留 `GOFLAGS` 里的其他标签，模拟器自测用 `GOFLAGS=-tags=tango_selftest bash mobile/ios/build.sh …` 构建（`scripts/smoke.sh ios-probe`、`ios-selftest` 已改）。`tango_selftest` 构建也带通道故障注入 `TANGO_IPC_LANE_FAULT`，新增 `scripts/smoke.sh ios-lanefault` 在模拟器上测 `up:post` 中途坏掉。**不兼容**：以前直接用普通 iOS 构建跑画布自测的，要加这个标签（`TANGO_SCHEME_SELFTEST` 只由 `examples/duplex-ios` 读，框架不读）。关闭开关（`TANGO_IPC_LANES_DARWIN=0`/`false`/`off`、`TANGO_IPC_LANES=0`）在所有平台的所有构建里都生效。

## [0.1.0] - 2026-11-14

首个公开版本。0.x 期间公开 API 可能有不兼容的变化。

**验证状态**：桌面端只在 macOS 实机验证；Windows、Linux 后端已实现，通过交叉编译与 CI 冒烟，尚未在实机上系统验证。iOS、Android 为实验性：iOS 已在真机（iPhone 12 Pro）上运行验证，Android 只在模拟器上验证。自绘 UI 为实验性，只在 macOS 上实机验证。

**API 基线**：这是第一个打标签的版本，也是兼容性检查的基线。Go 包按 `api/tiers.txt` 分为稳定与实验性两层，规则见 [docs/release.md](docs/release.md#api-稳定性)；之后稳定层的不兼容变化只进下一个 `0.MINOR.0` 并写明迁移方法。

### 新增

- **核心运行时**（根包 `tango`）：`App` / `Surface`，主线程队列与 `Post`、`Await`、`AwaitAsync`、`TryAwaitAsync`；生命周期事件、统一的应用事件（深链、打开文件、主题与显示器变化、Dock 重新打开、通知点击）、用户退出拦截、关闭最后一个窗口时的平台默认行为。
- **桌面后端**：macOS（AppKit + WKWebView）、Windows（Win32 + WebView2）、Linux（GTK 3 + WebKitGTK 4.1），均不需要 cgo；资源通过自定义 scheme 提供，不开本地端口。
- **窗口**：位置、尺寸限制、状态、居中、外观（隐藏标题栏 / 无边框、透明、毛玻璃与 Mica、置顶、不透明度）、面板 / 模态 / 表单窗口、无边框拖动区域、文件拖入与拖出、缩放、打印与导出 PDF、截图、页内查找、Cookie 与网站数据、User-Agent 与请求头。
- **WebView 策略**：导航策略、页面权限请求、新窗口请求、下载、HTTP 认证的处理函数。
- **IPC**（`ipc`、`bind`）：调用、双向事件、可取消且带背压的流（JS 打开或 Go 打开），反射绑定；`tan generate bindings` 生成 TypeScript 客户端。
- **前端运行时** `@tangoui/runtime`：`call` / `on` / `emit` / `stream`，以及 `Window`、`App`、`Theme`、`Screens`、`Clipboard`、`Dialog`、`Notify`、`Shell`、`Menu`、`Hotkey`、`Events` 模块；Go 侧 `jsapi` 按能力白名单开放，默认只开窗口自身、右键菜单和只读信息。
- **安全**：只接受资源 origin 与核心导航目标 origin 的消息；`shell` 协议白名单；`service/fileserver` 限制在目录内。
- **系统能力**（`sys/`）：剪贴板（文本、图片、文件）、对话框、菜单（应用、窗口、右键）、托盘、通知、全局与窗口快捷键、显示器、系统主题与页面同步、打开 URL 与文件、应用控制（徽标、进度、请求注意、Dock 图标）、开机启动、运行环境、最近文档、单实例、窗口状态记忆。
- **移动端**（实验性）：iOS（c-archive + 原生宿主）与 Android（c-shared + Java 宿主），用户代码零改动；权限、分享、触感、安全区、屏幕方向、生物识别、安全存储、相册与拍照、定位、远程推送（APNs；FCM 需自行接入）。
- **服务**（`service/`）：服务生命周期、应用目录、键值存储、日志、文件服务；签名的自动更新（`service/updater`：防降级、二进制补丁、启动确认与回滚，实验性）。
- **多语言**（`i18n`）：系统语言、语言匹配（简繁分流）、带具名参数与 CLDR 复数的文案目录；原生菜单标准项和对话框按钮支持 en、zh-CN、zh-TW、ja。
- **自绘 UI**（实验性，`ui`、`uihost`）：即时模式 API、Ant Design 与 Element Plus 两套主题令牌、约 90 个组件、无头 `Driver` 测试、`tan dev` 热加载；macOS 上 WebView 与自绘同窗（`uihost.Attach`）。
- **命令行 `tan`**：`init`（多种模板）、`dev`、`build`（桌面、iOS、Android）、`run`、`package`（dmg、NSIS、MSIX、tar.gz、AppImage）、`sign`（macOS 签名与公证、Windows Authenticode）、`keygen`、`release-manifest`、`sign-update`（更新清单与签名）、`generate bindings`、`doctor`。
- **示例**：`hello`、`runtime-demo`、`showcase`（IPC、流、系统能力、托盘、菜单、通知、主题跟随，带 `-smoke` 自检）等。
- **工程**：CI（lint、三平台测试与真实窗口冒烟、iOS 模拟器与 Android 模拟器冒烟）、文档站（VitePress，中文为主、英文首页与核心页面）。

- JS 运行时的 API 兼容检查：`runtime-js/etc/runtime.api.md`（API Extractor 报告，含各命名空间成员）与 `api/jsapi-methods.txt`（Go `jsapi` 与 TS 封装的方法名、事件名、错误码对账），CI 在漂移时失败；文档补充本地修改 runtime 的流程。

- **完整图标库**：新增 `ui/icon/element`（Element Plus 293 个）、`ui/icon/antd`（Ant Design 848 个，线框 / 实底 / 双色）、`ui/icon/lucide`（Lucide 2052 个及 300 个旧名别名，shadcn/ui 默认图标），由 `internal/cmd/icongen` 从官方 npm 包生成；图标是静态初始化的变量，程序只链接实际引用到的图标，调用各库的 `Register` 后可用 `icon.ByName("lucide:search")` 按名查找。
- **主题图标**：`theme.Theme.Icons`（`icon.Style`）让组件画出设计体系自己的图标：Ant Design 主题用 @ant-design/icons，Element Plus 主题用 Element Plus 图标，shadcn 主题用 Lucide 并把线宽改为 2；应用里用到的内置图标也会跟着替换。
- `ui/icon`：图标改为由多段 `Part`（填充 / 描边、主色 / 辅色）组成，支持任意 viewBox（`Box`）、自定义线宽、双色图标（`DrawOpts.Secondary`）、绘制时覆盖线宽（`DrawOpts.StrokeWidth`）、位图与单色蒙版图标（`FromImage`）、`Register` / `RegisterAs` 注册自定义图标；内置图标从 85 个增加到 136 个（调试、编辑、Git、窗口按钮等常用图标）。
- `ui/icon/filetype`：按文件名或扩展名解析文件类别并给出图标，三套设计体系各有一组；`filetype.Theme` 按 VS Code 文件图标主题的方式（文件名、扩展名、文件夹名）叠加自定义或插件提供的图标。
- **公开 API 分层与兼容性检查**：Go 包分为稳定与实验性两层（`ui`、`uihost`、`mobile`、`service/updater` 为实验性）；CI 新增 `API` 工作流，用 `scripts/apidiff.sh`（基于 apidiff）检查稳定包的不兼容变化，需要破坏兼容时给 PR 加 `api-break` 标签。见 [docs/release.md](docs/release.md#api-稳定性)。

- **组件补齐**（对照 Ant Design v6、Element Plus、Pro Components 与 shadcn/ui 的"部分"项，见 [docs/specs/ui-coverage.md](docs/specs/ui-coverage.md)）：
  - 新组件 `Menubar`（应用菜单栏）、`AspectRatio`、`Item`/`ItemGroup`、`ButtonGroup`、`MultiDatePicker`、`ColorPickerGradient`/`ColorPickerPanelGradient`、`StatisticTimer`、`ProFieldOf`。
  - Button 颜色 × 样式（`Color`/`Appearance`，13 个预设色）与 Element 的 success/warning/info/plain；Steps inline/panel 与自定义进度点；Segmented 竖向与胶囊形；Timeline 横向。
  - DatePicker `NeedConfirm`、按日期禁用时间（`DisabledTimes`）；DateTimePicker 禁用日期与快捷选项；Calendar `Range`。
  - Switch 任意值（`SwitchValue`）、切换前确认（同步/异步）、内嵌图标、外侧文字、大号与宽度；Checkbox/Radio 边框与按钮样式、尺寸，CheckboxGroup 最少/最多与整组禁用；InputTag 自定义分隔符、拖动排序、失焦保存。
  - AutoComplete/Mentions/Select/Cascader 的 `Variant`（`FieldVariant`）；Select 前缀与后缀图标；AutoComplete 聚焦触发；Mentions 清除与整体删除；Cascader 自定义搜索与显示；TreeSelect 父子不联动与自定义搜索。
  - Upload 图片列表与手动提交；Card 内页签；Countdown `OnChange`；Tour 每步遮罩/类型/按钮与自定义指示器、操作区，切步自动滚到目标；Alert 深色效果与居中；Message 位置、偏移、关闭按钮与朴素样式；MessageBox 区分取消与关闭、居中、可拖动、自定义图标；Pagination 自由排序（`Layout`）与页码数量。
  - ProForm 只读模式；ProField 单独渲染与读写切换；新增 13 种 valueType；SchemaForm `layoutType` 与列表字段；ProLayout 自动面包屑与各渲染钩子、页脚链接、固定侧栏；ProCard 底部操作栏。
- **CLI 契约**：`cmd/tan/testdata/cli.golden` 固定 `tan help` 与各子命令的参数（`TestCLIGolden`），参考站的参数列表由它生成；`tan.json` 的 JSON Schema `cmd/tan/tan.schema.json`（`TestConfigSchema` 保持同步）发布在 <https://tangoui.github.io/tango/schema/tan.schema.json>，`tan init` 在新项目的 `tan.json` 里写入 `"$schema"`，编辑器可据此补全和检查；`tan.json` 接受 `"$schema"` 键，遇到未知字段时提示可能需要更新的 tan。
- `tan dev` 判断应用是否用了 `uihost.Attach` 的符号名移到 `internal/devhost.AttachSymbol`，`uihost` 的测试固定它，改名或移动 `AttachWith` 会在测试里失败，而不是让热加载悄悄误判。

### 变更

以下只影响此前用伪版本跟踪 `main` 的用户。

- `tan package` 生成的 macOS `.dmg` 改用 LZMA 压缩（`hdiutil -format ULMO`，原为 UDZO/zlib），体积约小四分之一：最小 WebView 应用从 2.32 MiB 降到 1.80 MiB。需要 macOS 10.15 以上挂载，低于 tan 写入的最低系统版本 11.0。

冻结 API 前的一次性不兼容调整（[docs/specs/api-stability.md](docs/specs/api-stability.md) Phase 3，规则见 [docs/release.md](docs/release.md#api-稳定性)）。

- **结构体不可比较（R4）**：下列结构体的第一个字段改为 `_ [0]func()`，不能再用 `==` 比较，也不能写无键字面量（`T{a, b}` 改成 `T{Field: a, ...}`）。以后给它们加字段不再算破坏兼容。
  - 稳定层的 Options：`tango.SurfaceOptions`、`tango.WebViewOptions`、`asset.Options`、`asset.DevProxyOptions`、`jsapi.Options`、`service/fileserver.Options`、`service/log.Options`、`sys/biometric.Options`、`sys/flyout.Options`、`sys/location.Options`、`sys/media.PickOptions`、`sys/print.Options`（含有 `Options` 字段的 `service/fileserver.Server` 也随之不可比较）。
  - `ui` 的全部 `*W` 构建器与句柄（`Box`、`Context`、`Runner`、`Driver`、`Label`、`ScrollBox`、`AppAPI`、`ProSubmitter`、`TableFilterPanel`、`MessageRef`、`NotificationRef`）、`Locale` 及全部 `*Locale` 子结构，以及 `DriverOptions`、`WindowOptions`、`OverlayOptions`、`ContextMenuOptions`、`AppMessageConfig`、`AppNotificationConfig`、`ProSettings`、`Option`、`TabItem`、`StepItem`、`TransferItem`、`DatePreset`、`CheckCardOption`。
- **`ui` 构造函数返回专属类型（R2）**：
  - `Breadcrumb` 返回 `*BreadcrumbW`（原来返回 `int`）：`i := ui.Breadcrumb(c, ...)` 改成 `i := ui.Breadcrumb(c, ...).Clicked()`。
  - `CheckboxGroup` 返回 `*CheckboxGroupW`，`CheckAll` 返回 `*CheckAllW`（原来返回 `bool`）：`if ui.CheckboxGroup(...)` 改成 `if ui.CheckboxGroup(...).Changed()`。
  - `CardAction` 返回 `*CardActionW`（原来返回 `bool`），改用 `.Clicked()`；`CardMeta` 返回 `*CardMetaW`（原来无返回值）。
  - `Sider` 返回 `*SiderBoxW`，`Kbd`、`BadgeRibbon`、`ListItemMeta`、`ListActions`、`AnchorSection` 分别返回 `*KbdW`、`*BadgeRibbonW`、`*ListItemMetaW`、`*ListActionsW`、`*AnchorSectionW`（原来都返回 `*Box`）。这些类型内嵌 `*Box`，链式调用 `.Bg(...)` 等照常可用；需要 `*Box` 值时取 `.Box` 字段。
- **`layout.Option` 改为不透明类型**：原来是 `func(*layout.Style)`，现在是结构体，只能用 `layout` 包的构造函数（`Grow`、`W`、`H`、`Pad`、`Gap`、`Abs`……）得到，构造函数名称和签名不变。`layout.Style`、`Node`、`Pos`、`Solve`、`SolveAt` 移到内部包 `ui/internal/flexbox`。自己写的 `func(s *layout.Style){...}` 选项改用构造函数；新增 `layout.ScrollX/ScrollY/NoStretch/Stretch`（实验性）覆盖 `ui/mobile` 原来直接改字段的用法。传 `nil` 作为选项的地方改成 `layout.Option{}`。
- **`ProSettings.Apply` 应用 `FixSiderbar`**：以前这个字段被忽略、侧栏总是固定；现在 `FixSiderbar: false` 会让侧栏随页面滚动（`ProLayoutConfig.NoFixSiderbar`），与 `FixedHeader` 的处理一致。只填部分字段的 `ProSettings{...}` 请从 `DefaultProSettings()` 出发，否则侧栏和顶栏都不再固定。
- **`theme.NumComps` 改为未导出**（R1：计数常量每加一个组件就变值）。`theme.Comp` 的值只追加，文档不再把它和 `Components` 的字段顺序绑定。
- **枚举只追加（R1）**：`ui`、`ui/a11y`、`ui/input`、`ui/layout`、`ui/paint`、`ui/theme` 的枚举类型注释写明"只追加、零值不变"，现有常量值不变。
- **`asset.DevProxy` 恢复单参数（R3）**：`DevProxy(target string) http.Handler`；带选项的用法改为新增的 `DevProxyWith(target string, opts DevProxyOptions) http.Handler`。`DevProxy(url, opts)` 改成 `DevProxyWith(url, opts)`。

### 修复

- macOS：WebView 被键值观察（KVO）换成子类后，不含文件的拖动在 `TangoWebView` 的拖放方法里无限递归导致崩溃。现在调用父类时固定从 `TangoWebView` 开始查找。
- `icon.CheckFilled`、`CloseFilled`、`InfoFilled`、`WarningFilled` 原来只画一个实心圆，现在中间的符号是镂空的。
- **无障碍**：滚动或裁剪出视野、嵌套超过一层的内容（例如表单项里的滑块）不再从语义树里消失，读屏软件能找到它们并滚动显示（`ui/runner.go` `recordRects`）。所有平台的屏幕阅读器都受影响，在 iOS 真机上发现。
- **iOS 无障碍**：自绘界面的可编辑输入框对 VoiceOver 标记为文本输入：iOS 18.1 起用 `accessibilityTextInputResponder`，iOS 17–18.0 在提示里说明双击编辑。最低版本仍是 iOS 17。

### 验证

- iOS 首次真机运行（iPhone 12 Pro，iOS 27）：WebView 与自绘示例、触摸、输入法、Metal 与 CPU 渲染、无障碍，范围见 [docs/mobile.md](docs/mobile.md)。

### 安全

- **开发功能改为编译期开关 `tango_dev`**：默认构建（普通 `go build`/`go run`、goreleaser、`tan build` 含 `-debug`）即生产构建，不再响应 `TANGO_DEV_URL`、`TANGO_AUTOMATION*`、`TANGO_DEV_ROLE`、`TANGO_DEV_WINDOW_STATE` 等开发用环境变量，热加载宿主、自动化通道、开发代理不链接进二进制；未处理的 panic 默认弹框退出。`tan dev` 自动加 `-tags tango_dev`；`automation.Launch` 构建被测程序时也加。`tango_release` 标签不再起作用，仅作兼容保留。见 [docs/dev-builds.md](docs/dev-builds.md)。
- `asset.DevProxy` 默认只接受回环目标；要代理到其他主机用 `asset.DevProxyWith(target, asset.DevProxyOptions{AllowRemote: true})`。
- 资源源上 GET/HEAD 以外的跨源请求回 403（`Options.AllowCrossOriginAssets` 关闭）；macOS/iOS 后端用主文档 URL 补上 WebKit 缺失的 `Origin`。
- `tan dev` 热加载控制通道要求会话 token（`TANGO_DEV_TOKEN`），unix socket 权限 0600。

[未发布]: https://github.com/tangoui/tango/compare/v0.8.5...HEAD
[0.8.5]: https://github.com/tangoui/tango/compare/v0.8.4...v0.8.5
[0.8.4]: https://github.com/tangoui/tango/compare/v0.8.3...v0.8.4
[0.8.3]: https://github.com/tangoui/tango/compare/v0.8.2...v0.8.3
[0.8.2]: https://github.com/tangoui/tango/compare/v0.8.1...v0.8.2
[0.8.1]: https://github.com/tangoui/tango/compare/v0.8.0...v0.8.1
[0.8.0]: https://github.com/tangoui/tango/compare/v0.7.0...v0.8.0
[0.7.0]: https://github.com/tangoui/tango/compare/v0.6.0...v0.7.0
[0.6.0]: https://github.com/tangoui/tango/compare/v0.5.1...v0.6.0
[0.5.1]: https://github.com/tangoui/tango/compare/v0.5.0...v0.5.1
[0.5.0]: https://github.com/tangoui/tango/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/tangoui/tango/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/tangoui/tango/compare/v0.2.1...v0.3.0
[0.2.1]: https://github.com/tangoui/tango/compare/v0.2.0...v0.2.1
[0.2.0]: https://github.com/tangoui/tango/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/tangoui/tango/releases/tag/v0.1.0
