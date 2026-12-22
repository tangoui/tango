# Arco 对齐 · 其余对应件

组件交集取 `@arco-design/web-react@2.66.20/es/` 的公开组件目录与 Tango `ui/AUTHORING.md` §14。包版本及校验和见 [Arco 参考包](arco-reference.md)。

**64 个同名交集**　Affix、Alert、Anchor、AutoComplete、Avatar、BackTop、Badge、Breadcrumb、Button、Calendar、Card、Carousel、Cascader、Checkbox、Collapse、ColorPicker、ConfigProvider、DatePicker、Descriptions、Divider、Drawer、Dropdown、Empty、Form、Icon、Image、Input、InputNumber、InputTag、Layout、Link、List、Mentions、Menu、Message、Modal、Notification、PageHeader、Pagination、Popconfirm、Popover、Progress、Radio、Rate、Result、Select、Skeleton、Slider、Space、Spin、Statistic、Steps、Switch、Table、Tabs、Tag、TimePicker、Timeline、Tooltip、Transfer、Tree、TreeSelect、Upload、Watermark。

**异名对应**　Arco Grid 使用 Tango GridRow／Col，Typography 使用 Text／Title／Paragraph，VerificationCode 对应 OTP，ResizeBox 的面板拖动场景对应 Splitter。

**分批**　批 A、B、C 已覆盖其表内组件。DatePicker、TimePicker、Form、Upload 和 Arco 图标集在批 D。ConfigProvider、Affix 主要负责作用域或定位，其内容使用当前主题。Portal 和 Trigger 是 React 内部承载机制。Arco Comment 未找到同用途的 Tango 组件。

## 亮暗截图对照

| 组件 | 对齐 | 差异 |
| --- | --- | --- |
| Slider | 2 px 轨道、12 px 手柄、2 px 描边 | Tango 仍可显示双手柄、刻度、垂直方向和输入框。 |
| Rate | 24 px 星形、8 px 间距、默认高度和悬停比例 | 半星、悬停文本和当前图标路径沿用 Tango。 |
| InputNumber | 共用输入框填充、侧按钮三档宽度及字色 | 截图展示不同的步进按钮布局。Tango 继续支持侧按钮与堆叠按钮。 |
| Cascader | 36 px 项高度、120 px 最小列宽、选项起始内距 | Tango 并列示例多了展开、多选和状态，保留原有层级展示。 |
| TreeSelect | Select 的填充触发器与 Tree 的 32 px 下拉行 | Tango 保留标签折叠、节点图标和树中的勾选布局。 |
| Transfer | 200 px 列、40 px 标题、36 px 行、小圆角和标题底色 | 动作按钮、有选中项状态和页脚由现有框架展示。 |
| Calendar | 分隔线、选择和悬停色、迷你面板圆形日期标记 | Tango 全屏与面板布局沿用各自的日历构造。 |
| ColorPicker | 260 px 面板、12 px 内距、178 px 色域和 16 px 手柄 | 色域外的输入、色块、渐变与预设维持 Tango 结构。 |
| Anchor | 2 px 轨道与标题色、内距 | Tango 示例同时覆盖固定和滚动容器。 |
| Carousel | 24 px 箭头区、6 px 指示点、透明箭头填充 | 参考图及停止组合取各自示例。 |
| Mentions | 使用 Arco Input 与 Select 弹层令牌 | Tango 使用多行输入、匹配下拉与异步候选示例。 |
| Affix | 只为容器添加定位，标题和按钮用 Arco | 截图使用单按钮和工具条两种承载内容。 |
| BackTop | 40 px 圆形主色按钮、14 px 图标 | Tango 示例用滚动容器作为定位目标，默认边距和阴影仍有差异。 |
| AutoComplete | 复用 Input 填充、Select 选项行与弹层色 | 两侧示例的检索结果和菜单打开状态不同。 |
| Divider | 1 px 灰线、14 px 标题及文本色 | Tango 保留无标题、带标题和垂直变体。 |
| InputTag | 输入填充、Tag 的默认配色与共用字号 | Tango 的标签排序、关闭与折叠沿用现有体验。 |
| PageHeader | 垂直内距、标题与返回图标字号及颜色 | Tango 水平内距沿用同一个字段，React 起始 24 px、末尾 20 px。 |
| Result | 标题、说明字号和色 | Arco 是浅状态背景配小图标，Tango 结果图仍由框架状态绘制。 |
| Watermark | 文本按组件自身选项绘制 | 两侧示例的旋转与间距由各自的水印 API 决定。 |
| Layout | 全局容器背景及导航色 | Arco React 的 Layout 结构由内容和 CSS 指定，Tango 有自绘的页头、侧栏及页脚几何。 |
| Space | 使用原有间距档及本主题子控件 | 左右采用不同按钮数量与大小。 |
| Link | 使用 Arco 全局色板 | Tango 保留现有文本、下划线及悬停布局。 |
| Grid | 24 列和既有网格项目 | 样本中的列背景由演示自己设置。 |
| Typography | Arco 全局字号、文本级别和高亮色 | 保留现有标题及内嵌代码结构。 |
| VerificationCode | Tango OTP 与 Arco 输入填充 | 组内间隔、焦点与掩码仍用 Tango OTP 的布局。 |
| ResizeBox | Splitter 的面板分隔与拖动场景 | Tango 有独立多面板与收起控制。拖柄外观沿用框架。 |

参考图由 [remaining.mjs](../../../site/tools/arco-shots/remaining.mjs) 生成。

亮暗各比较 323 页节点与作用域计数。TransferAdvanced 的 36 px 行在同一视口少呈现一个项目。用上一批 Transfer 令牌复测恢复 25 项，双方启动与滚动运行数一致。ProListRequest 的一次暗色启动计数波动在独立复跑时消失。
