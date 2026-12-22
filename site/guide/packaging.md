# 打包、签名与自动更新

本页讲从 `tan build` 的产物到可以分发给用户的安装包：安装包格式、macOS 签名与公证、Windows Authenticode 签名、自动更新。移动端的签名见 [移动端](/guide/mobile#构建与签名)。

::: warning 验证状态
macOS 的打包、签名与公证流程已在本机使用；Windows（NSIS、MSIX、Authenticode）的安装运行尚未在实机验证。Linux 的 deb 和 AppImage 在 Debian 12 arm64 容器中用 Xvfb 运行过。CI 里的发布流程目前也不签名。
:::

## 安装包：tan package

```bash
tan package                                   # 本机平台
tan package -platform darwin/universal
tan package -platform windows/amd64,linux/amd64
tan package -platform windows/amd64 -format msix
```

`tan package` 先执行 `tan build`，再按平台生成：

| 平台 | 默认产物 | 需要的工具 |
|---|---|---|
| macOS | `.dmg`（含应用和指向「应用程序」的链接） | `hdiutil`（只能在 macOS 上做） |
| Windows | NSIS 安装器：按用户安装到 `%LOCALAPPDATA%\Programs`，开始菜单快捷方式，卸载项 | `makensis` |
| Windows（`-format msix`） | MSIX 包，需要 `windows.publisher` | `makeappx`，缺少时只生成包目录 |
| Linux | `.tar.gz`（可执行文件、图标、`.desktop`、按用户安装的脚本）与 AppImage | `appimagetool`（不在 PATH 时只生成 `.AppDir` 并提示） |

桌面产物通常以 `<Exe>-<version>-<os>-<arch>` 开头，裁剪后端的构建还会加上配置名。`tan.json` 的 `urlSchemes`、`fileAssociations`、`icon`、`copyright` 会写进各平台的元数据（Info.plist、安装器注册表项、`.desktop` / MIME 包、AppxManifest）。

Linux 可用 `-format tar,appimage,deb,rpm,flatpak` 中的任意子集。`deb` 和 `rpm` 由 tan 写出，`flatpak` 有 `flatpak-builder` 才会打出 bundle。 [Linux 打包](https://github.com/tangoui/tango/blob/main/docs/linux-packaging.md)

### 多语言应用名

在 `tan.json` 中为应用配置本地化显示名。`name` 仍提供默认显示名、包名和可执行文件名。

```json
{
  "name": "Yingxia",
  "localizedNames": { "zh-Hans": "影匣", "zh-Hant": "影匣", "ja": "エイキョウ" }
}
```

- macOS 和 iOS 从应用包的 `InfoPlist.strings` 读取名称。tan 将这些语言并入 `localizations`。macOS 输入法也使用这套资源。未指定 `displayName` 的辅助 App 使用「本地化主名 (辅助名)」，指定了 `displayName` 的辅助 App 始终使用该名称。
- Linux 的 deb、rpm、AppImage、Flatpak 和 tar 共用应用菜单条目。`zh-Hans`、`zh-Hant` 分别映射为 `zh_CN`、`zh_TW`，`pt-BR` 映射为 `pt_BR`，`ja` 保持原样。中文标签带显式地区时保留该地区，例如 `zh-Hant-HK` → `zh_HK`。其他文字系统写为 locale 修饰符，例如 `sr-Latn-RS` → `sr_RS@latin`。含变体或扩展子标签、纯私用标签及祖父标签只供支持它们的平台使用。
- NSIS 安装时按安装器语言选定桌面快捷方式、开始菜单文件夹和卸载列表的显示名。系统语言缺少对应翻译时使用 `name`。以后切换系统语言，已创建的快捷方式仍使用安装时的名字。自定义 NSIS 模板负责使用本地化变量。
- MSIX 需要 Windows SDK 的 `makepri` 生成 `resources.pri`。缺少 `makepri` 时 tan 会提示并在包和布局中使用 `name`。Android 使用 `name`。

### 桌面辅助程序

`desktopHelpers` 为每个桌面目标运行配置里的构建命令。macOS 随 `.app` 放入 `Contents/Helpers/`。Windows 随 NSIS 或 MSIX 放入 `cli/`。Linux 的 tar 包将辅助程序放入 `cli/`，安装脚本安装到 `$PREFIX/lib/<Exe>/`。AppImage 放入 `usr/bin/cli/`，deb / rpm 放入 `/usr/lib/<Exe>/`，Flatpak 放入 `/app/lib/<Exe>/`。 [配置字段](/reference/tan-json#桌面构建)

### macOS 辅助 App

通过 `macos.helperApps` 为后台角色声明独立的应用包。

```json
{
  "macos": {
    "helperApps": [
      {"name": "daemon", "displayName": "Notes Menu Bar"}
    ]
  }
}
```

`tan build` 在主包内生成 `Contents/Helpers/daemon.app`。辅助包的 `LSUIElement` 让 macOS 从启动时就按菜单栏应用处理。包 ID 默认为主包 ID 加 `.daemon`，可用 `id` 指定。辅助 App 继承主 App 的版本和图标，使用独立的可执行文件副本。生成一个辅助 App 会多占一份可执行文件的空间，通用构建的每份副本都包含 arm64 和 x86_64。

#### 共享可执行文件

辅助 App 默认各带一份完整的可执行文件，体积随辅助 App 数量成倍增加。设置 `macos.sharedExecutablePackage` 后，`tan build` 和 `tan package` 在 macOS 上把 Go 代码编译成一份动态库 `Contents/Frameworks/libtango-app.dylib`，主 App 和每个辅助 App 只放一个很小的原生启动器，启动后加载这份库。各 App 的包 ID、可执行文件路径和 `Info.plist` 都不变，登录项、通知授权和钥匙串访问仍按原来的身份处理。

```json
{
  "macos": {
    "helperApps": [{"name": "daemon"}],
    "sharedExecutablePackage": "./internal/bundleentry"
  }
}
```

该字段指向项目内的一个 cgo `main` 包，导出 `TangoMain(int argc, char **argv)`。启动器在进程的原始主线程上调用它，入口函数应锁定线程、还原 `os.Args`，再调用应用原有的主函数：

<!-- no-compile -->
```go
//go:build darwin && !ios && cgo

package main

import "C"

import (
	"os"
	"runtime"
	"unsafe"

	"example.com/notes/internal/app"
)

//export TangoMain
func TangoMain(argc C.int, argv **C.char) {
	runtime.LockOSThread() // AppKit 必须在启动器的原始线程上运行
	defer runtime.UnlockOSThread()
	args := unsafe.Slice(argv, int(argc))
	os.Args = make([]string, len(args))
	for i, arg := range args {
		os.Args[i] = C.GoString(arg)
	}
	app.Main()
}

func main() {}
```

`os.Executable()` 返回当前启动器的路径，按可执行文件路径判断角色或自启子进程的代码无需修改。该设置只影响 macOS 打包；`go build`、`go run`、测试以及 Linux、Windows 构建照常使用根目录的 `main` 包。删除该字段即恢复为复制可执行文件。构建需要 cgo 和 Xcode 命令行工具。

ad-hoc 签名和 `tan sign` 都先签共享库（如有），再签辅助包，最后签主包。公证提交包含全部辅助包的主 App。可用 `codesign --verify --deep --strict MyApp.app` 验证整包。 [菜单栏应用](/guide/menu-tray#后台常驻-菜单栏应用)

## 随包原生库

如果应用依赖 libmpv 等动态库，可在 `tan.json` 声明已有文件；`tan` 不会替你下载库，也不会自动补齐它的依赖。以下是 Windows x64 配置片段，路径相对于项目目录：

```json
{
  "nativeLibraries": [
    { "target": "windows/amd64", "path": "vendor/win-x64/libmpv-2.dll", "licenses": ["vendor/mpv/COPYING.LGPL"] }
  ]
}
```

Windows 将 DLL 放在主程序旁，许可证放在 `licenses`；NSIS 和 MSIX 均包含这些文件。macOS 使用 `.dylib`，库进入 `Contents/Frameworks`，许可证进入 `Contents/Resources/licenses`。需随包分发的依赖库也要逐个列出；构建 macOS 通用包时库本身须含两种架构。`nativeLibraries` 不接受 Linux 目标；Linux 视频应用应单独声明系统 libmpv 运行时依赖。

## macOS：签名与公证

`tan build` 给 `.app` 做 ad-hoc 签名，本机能运行；分发给别人需要 Developer ID 签名和公证：

```bash
export TANGO_SIGN_IDENTITY="Developer ID Application: Example Ltd (TEAMID)"
export TANGO_NOTARY_PROFILE=notary          # xcrun notarytool store-credentials 存的 profile
tan sign -notarize build/darwin-arm64/Hello.app
tan sign -notarize build/Hello-1.0.0-darwin-arm64.dmg
```

| 参数 / 环境变量 | 说明 |
|---|---|
| `-identity` / `TANGO_SIGN_IDENTITY` | codesign 身份 |
| `-entitlements` / `macos.entitlements` | entitlements plist |
| `-notarize` | 提交公证并装订票据 |
| `-profile` / `TANGO_NOTARY_PROFILE` | notarytool 钥匙串 profile；或者用 `TANGO_APPLE_ID`、`TANGO_APPLE_TEAM_ID`、`TANGO_APPLE_PASSWORD`（App 专用密码） |

macOS 通知要求应用从带 Bundle ID 的 `.app` 运行。在临时目录里测试遇到 `Notifications are not allowed for this application` 时，将包移到 `/Applications` 或 `~/Applications` 后重新启动。详见[通知排障](/guide/system/notify#macos-通知排障)。

## Windows：Authenticode

```bash
export TANGO_WINDOWS_CERT_PASSWORD=...      # 密码只来自环境变量或参数，不写进 tan.json
tan sign build/windows-amd64/Hello.exe
tan sign build/Hello-1.0.0-windows-amd64-setup.exe
```

```json
{
  "windows": {
    "certificate": "windows/codesign.pfx",
    "timestampURL": "http://timestamp.digicert.com",
    "publisher": "CN=Example Ltd, O=Example Ltd, C=US"
  }
}
```

在 Windows 上用 `signtool`（Windows SDK），其他系统上用 `osslsigncode`；证书是 PKCS#12（`.pfx`）。配置了证书时 `tan package` 会先签可执行文件再打包。细节见仓库的 [docs/windows.md](https://github.com/tangoui/tango/blob/main/docs/windows.md)。

## 系统输入法

用 [`sys/ime`](/guide/system/ime)（实验性）写的输入法，在 `tan.json` 顶层加 `inputMethod`，打包产物就是可以安装的系统输入法：

```json
"inputMethod": {
  "language": "zh-Hans",
  "modes": [
    {"id": "zh", "label": "中文", "short": "中", "icon": "assets/mode-zh.tiff"},
    {"id": "en", "label": "英文", "short": "英", "icon": "assets/mode-en.tiff"}
  ]
}
```

- **macOS**：`tan build` 生成输入法应用包，应用 `id` 必须含 `.inputmethod.`。放进 `~/Library/Input Methods/`（或 `/Library/Input Methods/`）后**注销并重新登录**，系统输入菜单才会列出它；再到「系统设置 → 键盘 → 文字输入」添加。模式图标按 16×16 pt 绘制，尺寸不对时 `tan build` 会警告。
- **Windows**：`tan package -platform windows/amd64` 生成机器级 NSIS 安装包（需要 UAC），桥接 DLL 由 tan 按应用依赖的 Tango 版本下载并校验。安装包默认不签名，启用了「智能应用控制」的 Windows 11 可能拒绝加载，正式分发请配置 `windows.certificate`。
- **Linux**：`tan package -format deb` / `rpm` 安装 IBus 组件；在同架构、装有 Fcitx5 开发库的 Linux 上打包时还会附带 Fcitx5 插件，否则只生成 IBus 包。安装后重启输入法框架。

字段说明见 [tan.json：inputMethod](/reference/tan-json#inputmethod)，各平台细节见仓库的 [docs/packaging.md](https://github.com/tangoui/tango/blob/main/docs/packaging.md)。

## 自动更新

`service/updater` 给桌面应用做签名的自动更新：取签名的更新清单 → 拒绝比当前（或曾见过的）更旧的版本 → 下载二进制补丁或完整包并校验 → 应用退出后安装 → 新版本没有确认启动成功就回滚。

<!-- go-imports: github.com/tangoui/tango/service/updater github.com/tangoui/tango -->
<!-- go-imports: context -->
<!-- go-params: app *tango.App, ctx context.Context -->
<!-- go-params: notesPubKey string, version string, showProgress func(updater.Event) -->
<!-- go-use: err -->
<!-- snippet -->
```go
u := &updater.Updater{
    ManifestURL: "https://example.com/notes/latest.json",
    PublicKey:   notesPubKey,          // tan keygen 生成的 .pub
    Version:     version,              // 当前版本（SemVer）
    AppID:       "com.example.notes",  // 清单里的 app 必须一致
    OnEvent:     func(e updater.Event) { showProgress(e) },
}
u.Confirm()                            // 每次启动尽早调用：确认新版本启动成功
rel, err := u.Check(ctx)               // nil, nil：已是最新
if rel != nil {
    p, err := u.Download(ctx, rel, "") // 先试补丁，失败回落到完整包
    if err == nil {
        if err := u.Apply(p); err == nil {
            app.Quit()                  // 更新进程等待应用退出再安装
        }
    }
}
```

安装方式按平台不同：macOS 替换 `.app` 包；Windows 替换可执行文件或运行安装器；Linux 替换 AppImage 或安装目录。

### 签名密钥与更新清单

```bash
tan keygen -o update           # 生成 update.key（私钥，保密）和 update.pub（公钥，编进应用）
tan package                    # 先做出本次发布的安装包 / 应用
tan release-manifest -key update.key -prev ../release-1.3.0 -url https://example.com/notes/
                               # 在 release/ 下生成更新文件、相对上一版的二进制补丁和签名的 latest.json
tan sign-update -key update.key latest.json   # 只重新签名一个手改过的清单
```

把 `release/` 的内容上传到 `Updater.ManifestURL` 所在位置即可。`-windows exe|nsis` 选择 Windows 更新方式（替换可执行文件或运行安装器），`-linux appimage|dir` 选择 Linux 的方式，`-notes` 写更新说明。私钥也可以通过 `TANGO_UPDATE_KEY_FILE` 或 `TANGO_UPDATE_KEY`（base64）提供，适合 CI。`Updater.PublicKeys` 可以同时信任多个公钥，用来轮换密钥：先发布带新公钥的版本，再用新私钥签名。

::: info
清单格式（平台条目、补丁、签名信封）见 [service/updater 的 API 参考](/reference/api/service-updater)；完整参数见 [命令行 tan](/reference/cli#完整参数)。自动更新属于实验性功能，Windows、Linux 的安装流程尚未实机验证。
:::

## 发布 TanGo 自己

推送根模块标签后，发布工作流会构建 `tan` 附件，用它生成项目并核对 Go 依赖、npm runtime 和 AI 技能的版本。公开 GitHub Release 前，维护者还会推送同版本的 `cmd/tan` 子模块标签并验证 `go install`。完整清单见仓库的 [docs/release.md](https://github.com/tangoui/tango/blob/main/docs/release.md)。
