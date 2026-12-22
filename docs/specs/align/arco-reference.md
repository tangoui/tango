# Arco 参考包和色板

| npm 包 | 版本 | tarball SHA-256 |
| --- | --- | --- |
| `@arco-design/web-react` | 2.66.20 | `21eacd1a3f3aec04d50d55d8ad3c1e2f060343b06fdbae1de67bbf85568076fd` |
| `@arco-design/color` | 0.4.0 | `d160fd0852288116accaab6aa7631662f205bdf45a85d613ff613ba105042aa3` |

React 包的 `@arco-design/color` 依赖范围是 `^0.4.0`，色板包的 `color` 依赖范围是 `^3.1.3`。生成测试向量时使用 `color@3.2.1`。参考包解在 `/tmp/tango-arco-ref/web-react` 和 `/tmp/tango-arco-ref/color`。

色板向量取自 `@arco-design/color` 的 `generate(seed, {list: true, dark})`，见 [arco_palette.json](../../../ui/theme/testdata/arco_palette.json)。亮色以输入色作为第 6 阶。暗色按反向亮阶取色相和明度，再按暗色公式计算饱和度。对照覆盖默认主色、成功、警告、危险、定制主色、黑白和灰阶。

React 的 `es/style/theme/color/compiled-colors.less` 与 JS 包的 280 个预设色阶有三处差异，均为暗色第 5 阶。

| 色板 | React 2.66.20 | color 0.4.0 |
| --- | --- | --- |
| arcoblue | `#306EFF` | `#306FFF` |
| orange | `#FF8B1F` | `#FF8D1F` |
| blue | `#4699FA` | `#469AFA` |
