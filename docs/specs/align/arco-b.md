# Arco 对齐 · 数据展示

参考 React 2.66.20 的各组件 `style/token.less`。浏览器真实挂载 React 组件后截图，Tango 栏由 gallery 的 CPU 渲染器生成。版本与校验和见 [Arco 参考包](arco-reference.md)。

| 组件 | 对齐的令牌 | 截图中的差异 |
| --- | --- | --- |
| Table | 三档单元格内距、表头底色与字重、外框、排序底色、展开按钮和选择列宽度 | Tango 的表头分隔及选中行延用原有结构，示例含排序、选中和悬浮动作。 |
| List | 默认 13 px 上下／20 px 左右项目内距，小号和大号内距、外框、描述和动作间距 | Tango 的 ListItemMeta 与 ListActions 使用示例的头像、文字和分页结构。 |
| Tree | 32 px 节点行高、切换图标大小、选中文字和连接线颜色 | Tango 使用同一行容纳图标、复选框及文字。缩进和选中高亮范围沿用此结构。 |
| Descriptions | 有边框的单元格内距、默认尺寸、标题间距、标签及分隔线颜色 | Tango 可带列后缀、默认冒号和额外按钮。 |
| Card | 标题最低高度、正文内距、标题字重、边框与悬停阴影 | Tango 的内容继承正文色，Arco 卡片内容默认使用 color-text-2。 |
| Collapse | 标题上下与左右内距、箭头大小和间距、内容填充及外框 | Tango 的现有展开标记是折线，React 参考为实心三角。 |
| Tabs | 默认线型、文字颜色和基线粗细、卡片高度及内距 | React 的 capsule 使用独立轨道和选中填充，默认 line 对应 Tango 的默认样式。现有 Tango Tabs 变体可选 line、Card 和 BorderCard，胶囊参考图已单独保留。 |
| Timeline | 默认实心 6 px 圆点、1 px 轴线、标签颜色和字号 | Tango 的标签及时间可分布在轴线两侧，最小项高度由内容决定。 |
| Statistic | 26 px／500 字重的数值、标题间距与颜色、14 px 附缀 | Tango 的数值换行与 Countdown 示例仍使用本身的布局。 |
| Avatar | 默认 40 px、20 px 字号、组内重叠、方形半径和底色 | Tango 的组描边仍使用已有像素宽度，左右示例的头像内容与组大小不同。 |
| Image | 占位背景、预览操作图标、工具栏颜色及关闭控件尺寸 | Tango 保留现有预览工具排列以及可选蒙版，React 示例以带内置说明的图片为主。 |
| Empty | 48 px 图片尺寸、图文间距、内距和说明颜色 | Tango 的默认图仍使用框架插画。React 使用 Arco IconEmpty，图标集接入在批 D。 |

比较脚本见 [data.mjs](../../../site/tools/arco-shots/data.mjs)。

Gallery 的计数对照覆盖 323 页及两个色调。表格行距影响同一视口内的行数和首次布局的测量补帧。树行高度和卡片内距也影响可见行与滚动命中。用 Task 3 的 Table、Tree 和 Card 令牌复测，21 页恢复到对应 Ant 计数。其余三页是已有的日期选择器网格差异。
