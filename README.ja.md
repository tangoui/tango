<p align="center">
  <img src="site/public/readme-hero.svg" width="1280" alt="TanGo — Go application framework for desktop and mobile">
</p>

<p align="center"><strong>使い慣れた Web 技術で。Go で描く UI で。OS の機能とともに。</strong></p>

<p align="center">
  <a href="site/en/index.md">ドキュメント</a> ·
  <a href="site/en/guide/getting-started.md">クイックスタート</a> ·
  <a href="https://pkg.go.dev/github.com/tangoui/tango">Go API</a> ·
  <a href="CHANGELOG.md">変更履歴</a>
</p>

<p align="center">
  <a href="https://github.com/tangoui/tango/actions/workflows/ci.yml"><img src="https://github.com/tangoui/tango/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://pkg.go.dev/github.com/tangoui/tango"><img src="https://pkg.go.dev/badge/github.com/tangoui/tango.svg" alt="Go Reference"></a>
  <a href="https://www.npmjs.com/package/@tangoui/runtime"><img src="https://img.shields.io/npm/v/@tangoui/runtime?color=3b6cf6" alt="npm runtime"></a>
  <a href="go.mod"><img src="https://img.shields.io/badge/Go-1.27%2B-00ADD8?logo=go&amp;logoColor=white" alt="Go 1.27+"></a>
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-MIT-19b394" alt="MIT License"></a>
</p>

<p align="center"><a href="README.md">English</a> · <a href="README.zh-CN.md">简体中文</a> · <a href="README.zh-TW.md">繁體中文</a> · <strong>日本語</strong></p>

TanGo は **macOS、Windows、Linux、iOS、Android** 向けの Go アプリケーションフレームワークです。システム WebView と好みのフロントエンドを使うことも、Go のコンポーネントでデスクトップ UI を描画することも、両方を同じデスクトップウィンドウに組み合わせることもできます。

<p align="center">
  <img src="site/public/screenshots/showcase.png" width="1100" alt="TanGo Showcase">
  <br>
  <sub>TanGo アプリの実例。システム WebView から、呼び出し・イベント・ストリームを通じて Go サービスを利用できます。</sub>
</p>

> **初期の 0.x バージョンです。** 公開 API は 1.0 までに変更される可能性があります。モバイルと Go 描画 UI は実験的機能です。検証範囲は下のプラットフォーム表をご確認ください。

## TanGo を選ぶ理由

| 機能 | できること |
| --- | --- |
| 自由に選べるフロントエンド | システム WebView で HTML、TypeScript、React、Vue、shadcn/ui を利用できます。標準テンプレートは npm 不要です。 |
| Go で書く UI | Arco Design、Ant Design、Element Plus、shadcn のテーマとダークモードに対応したコンポーネント群。チャート、フォーム、テーブルも揃っています。 |
| 呼び出し・イベント・ストリーム | Go メソッドのバインディング、TypeScript クライアント生成、双方向イベント、キャンセルとバックプレッシャーに対応したストリーム。 |
| OS の機能との連携 | メニュー、トレイ、ダイアログ、通知、クリップボード、ショートカット、ディスプレイ、システム外観を個別の Go パッケージで提供します。 |
| 明示的なページ権限 | ページから利用できるシステム API を Go 側の許可リストで制御し、ブリッジでメッセージの送信元も検証します。 |
| 開発から配布まで | テンプレート、自動再ビルド、Go 描画ウィンドウのホットリロード、パッケージ化、コード署名、署名付き自動更新。 |

## UI の作り方を選ぶ

| UI | 用途 | テンプレート |
| --- | --- | --- |
| **WebView** | 既存の Web 技術から、Go サービスと OS の機能を利用するアプリ。 | `vanilla` · `vanilla-ts` · `react-ts` · `vue-ts` · `shadcn` |
| **Go 描画 UI** | Web フロントエンドを使わず、Go コンポーネントで作るデスクトップ UI。 | `ui` |
| **ハイブリッド** | WebView と Go 描画パネルを同じデスクトップウィンドウに配置するアプリ。 | `hybrid` |

iOS と Android では、WebView ページに加えて実験的な Go 描画ページも利用できます。詳しくは[モバイルのセットアップ](docs/mobile.md)を参照してください。デスクトップのハイブリッドアプリは Go コードの変更時に再起動し、Canvas のホットリロードは利用しません。

## 開発を始める

**Go 1.27+** が必要です。TanGo のデスクトップバックエンドは cgo を必要としません。C ライブラリをリンクするアプリは `tan.json` で `"cgo": true` を指定できます。WebView アプリの実行先にはシステム WebView のライブラリが必要です。モバイルビルドには各プラットフォームの SDK が必要です。

```bash
go install github.com/tangoui/tango/cmd/tan@latest
tan init hello          # HTML/CSS/JS のみ。npm 不要
cd hello
tan dev                 # Go コードの変更時に自動で再ビルド
tan build               # build/ にリリースビルドを生成
```

`go build` や `go run .` を直接実行した場合も本番ビルドになります。ホットリロード、自動化チャネル、フロントエンド開発サーバーのプロキシは `-tags tango_dev` 付きの開発ビルドで利用できます。`tan dev` はこのタグを自動で追加します。[開発機能と本番ビルド](docs/dev-builds.md)を参照してください。

<details>
<summary>別のテンプレートから始めることもできます。</summary>

```bash
tan init -template react-ts my-react-app   # React + TypeScript + Vite
tan init -template vue-ts my-vue-app       # Vue + TypeScript + Vite
tan init -template shadcn my-shadcn-app    # React + Tailwind CSS + shadcn/ui
tan init -template ui my-go-app            # Go 描画コンポーネント
tan init -template hybrid my-hybrid-app    # WebView + Go 描画ツールパネル
```

</details>

シミュレータまたは接続済み Android 端末で実行（実験的）：

```bash
tan run -platform ios-simulator
tan run -platform android
```

SDK、署名、端末の要件は[モバイル設定（中国語）](docs/mobile.md)をご覧ください。

## MCP で AI アシスタントを接続する

`tan mcp` を使うと、MCP クライアントから Tango プロジェクトの情報を取得し、ビルドや開発ビルドの UI 操作ができます。Claude Code の場合は、プロジェクトのルートに `.mcp.json` を作成します。

```json
{
  "mcpServers": {
    "tango": { "command": "tan", "args": ["mcp", "-root", "."] }
  }
}
```

そのディレクトリで Claude Code を起動し、引数 `{}` で `tango_project_inspect` を呼び出すよう依頼します。アプリを起動せずにプロジェクト情報を確認できます。ビルド・起動ツールはプロジェクトのコードを実行するため、信頼できるプロジェクトでのみ有効にしてください。UI 自動化やローカル HTTP の設定は [MCP ガイド](docs/mcp.md)を参照してください。

## Go サービスをページから呼び出す

IPC ルーターとランタイムブリッジを設定したアプリでは、Go サービスを次のように公開できます。

```go
type Greeter struct{}

func (Greeter) Hello(name string) string {
	return "Hello, " + name + "!"
}

// アプリの IPC ルーターに登録。
func registerServices(router *ipc.Router) error {
	return bind.Register(router, "Greeter", Greeter{})
}
```

ページ側から呼び出します。

```javascript
const message = await window.tango.call("Greeter.Hello", "TanGo");
// "Hello, TanGo!"
```

`tan generate bindings` で型付き TypeScript クライアントを生成できます。実行可能な [hello サンプル](examples/hello)には、ブリッジの設定、イベント、ストリームが含まれます。

## プラットフォーム対応

| 対象 | UI | 検証範囲 |
| --- | --- | --- |
| **macOS** | システム WebView · Go 描画 UI · ハイブリッド | macOS 実機で検証済み。 |
| **Windows** | システム WebView · Go 描画 UI · ハイブリッド | 実装済み。クロスコンパイルと CI スモークテストに対応。体系的な実機検証は未完了。 |
| **Linux** | システム WebView · Go 描画 UI · ハイブリッド | 実装済み。クロスコンパイルと CI スモークテストに対応。体系的な実機検証は未完了。 |
| **iOS** | システム WebView · Go 描画 UI | 実験的。シミュレータで検証済み。加えて実機 1 台（iPhone 12 Pro、iOS 27）で WebView と Go 描画のサンプルを確認：タッチ、入力メソッド、Metal と CPU 描画、アクセシビリティ。より広い実機検証は未完了。 |
| **Android** | システム WebView · Go 描画 UI | 実験的。WebView と Go 描画のサンプルをエミュレータで動作確認済み。実機検証は未完了。 |

機能はプラットフォームによって異なります。[WebView 対応表](docs/webview.md)、[モバイル機能](docs/mobile.md)、[ランタイム API](docs/runtime-api.md)をご確認ください。これらの詳細資料は中国語です。Android プッシュ通知にはアプリ側の FCM 統合が必要です。Play Billing と iOS Widget は内蔵していません。

## サンプルを試す

| サンプル | 内容 |
| --- | --- |
| [`examples/showcase`](examples/showcase) | 呼び出し、イベント、ストリーム、メニュー、トレイ、通知、システムテーマとの連動。 |
| [`examples/hello`](examples/hello) | 小さなエンドツーエンドのブリッジサンプル。 |
| [`examples/runtime-demo`](examples/runtime-demo) | JavaScript から OS の機能を利用。 |
| [`examples/ui-window`](examples/ui-window) | Go で描画するデスクトップウィンドウ。 |
| [`examples/ui-gallery`](examples/ui-gallery) | コンポーネント、テーマ、チャート、フォームのギャラリー画像を生成。 |
| [`examples/webview-overlay`](examples/webview-overlay) | WebView と Go 描画コンテンツを同じデスクトップウィンドウに配置。 |
| [`examples/mobile-hello`](examples/mobile-hello) | モバイルのページ、ライフサイクル、OS 機能のデモ。 |
| [`examples/ledger`](examples/ledger) | 自前描画 UI の家計簿アプリ一式：トレイ、CSV 出力、`tan build` でのパッケージング。 |
| [`examples/ui-hotreload`](examples/ui-hotreload) | `tan dev` での自前描画 UI のホットリロード（再ビルド後も状態を保持）。 |
| [`examples/editor-demo`](examples/editor-demo) | `ui/editor` コードエディタ。大きなファイルをバックグラウンドで構文ハイライト。 |
| [`examples/a11y-demo`](examples/a11y-demo) | スクリーンリーダー（VoiceOver）から見た自前描画 UI とアクセシビリティ自己チェック。 |
| [`examples/i18n-demo`](examples/i18n-demo) | システム言語、アプリのメッセージカタログ、ローカライズされたネイティブメニュー。 |
| [`examples/app-demo`](examples/app-demo) | 終了の確認、ディープリンクとファイルを開く、単一インスタンス。 |
| [`examples/webview-demo`](examples/webview-demo) | WebView の高度な機能：権限、ダウンロード、Cookie、認証、ページ内検索、PDF/PNG キャプチャ。 |
| [`examples/print-demo`](examples/print-demo) | システムの印刷ダイアログ、PDF 出力、ドキュメントと画像の印刷。 |
| [`examples/system-demo`](examples/system-demo) | 画面、テーマ、シェル、自動起動、環境情報の統合チェック。 |
| [`examples/sysx-demo`](examples/sysx-demo) | セキュアストレージ、電源、ネットワーク、トレイのフライアウト、Dock メニュー／ジャンプリスト、ファイルのドラッグアウト。 |
| [`examples/notify-demo`](examples/notify-demo) | クリップボード画像、グローバルホットキー、通知、ウィンドウショートカットのスモークテスト。 |

このリポジトリのチェックアウト内で実行します。

```bash
go run ./examples/showcase
```

## TanGo で作られたプロジェクト

| プロジェクト | 概要 |
| --- | --- |
| [MinCode](https://github.com/tangoui/mincode) | オープンソースのデスクトップ開発ワークスペース。ターミナル、SSH/SFTP、データベース、HTTP デバッグ、ノート、AI アシスタント、AI CLI セッションを 1 つのアプリにまとめています。Vue のフロントエンドをシステム WebView で動かし、`tan package` でパッケージ化（macOS・Windows・Linux の x64／ARM64 向けインストーラーは約 11–16 MB）、`service/updater` で GitHub Releases から自動更新します。AGPL-3.0。 |

## ドキュメント

| トピック | 資料 |
| --- | --- |
| はじめに | [英語ガイド](site/en/guide/getting-started.md) · [CLI（英語）](site/en/reference/cli.md) · [Go API](https://pkg.go.dev/github.com/tangoui/tango) |
| コアとブリッジ | [アーキテクチャ](docs/architecture.md) · [ランタイム API](docs/runtime-api.md) · [WebView](docs/webview.md) |
| ビルドと配布 | [リリース](docs/release.md) · [パッケージ化](docs/packaging.md) · [Windows](docs/windows.md) · [Linux](docs/linux-packaging.md) · [自動更新](docs/updates.md) |
| OS 連携 | [モバイル](docs/mobile.md) · [権限](docs/mobile-permissions.md) · [アイコン](docs/icons.md) · [印刷](docs/print.md) |
| 品質とツール | [開発機能と本番ビルド](docs/dev-builds.md) · [アクセシビリティ](docs/accessibility.md) · [自動化](docs/automation.md) · [tan mcp](docs/mcp.md) · [Panic 処理](docs/panics.md) · [CI](docs/ci.md) |

README は英語・簡体字中国語・繁体字中国語・日本語で提供しています。詳細ドキュメントは主に中国語です。英語ガイドと自動生成の Go API リファレンスもあります。

## コントリビュート

Issue とプルリクエストを歓迎します。開発手順と DCO の署名要件は [CONTRIBUTING.md](CONTRIBUTING.md) をご確認ください。[行動規範](CODE_OF_CONDUCT.md)を守り、脆弱性は [SECURITY.md](SECURITY.md) に従って非公開で報告してください。

---

<p align="center"><a href="LICENSE">MIT</a> © 2026 TanGo contributors.</p>
