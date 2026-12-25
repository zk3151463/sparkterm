<p align="left"><a href="README.md">English</a> · <a href="README_ZH.md">简体中文</a> · <a href="README_ZH_TW.md">繁體中文</a> · <a href="README_KO.md">한국어</a> · <strong>日本語</strong></p>

<p align="center">
  <a href="https://zk3151463.github.io/sparkterm/"><img alt="公式サイト" src="https://img.shields.io/badge/%E5%85%AC%E5%BC%8F%E3%82%B5%E3%82%A4%E3%83%88-zk3151463.github.io%2Fsparkterm-1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm/releases/latest"><img alt="最新リリース" src="https://img.shields.io/github/v/release/zk3151463/sparkterm?color=1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-zk3151463%2Fsparkterm-181717"></a>
  <a href="https://github.com/zk3151463/sparkterm/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/zk3151463/sparkterm?color=1984FC"></a>
</p>

<h1 align="center">SparkTerm · 拾光终端</h1>

**漫客（Manke）による、AI アシスタント内蔵のローカルターミナル。**

SparkTerm は、このコンピューターのシェルを対象にしたネイティブ UI のターミナルです。タブと分割ペインに対応し、ターミナルのすぐ隣に AI アシスタントが常駐して、terminal の出力を読み取り、コマンドを打ち返して実行します。リモートホストの設定は不要です。

© 漫客（Manke）。ライセンスは [LICENSE](LICENSE) を参照してください。

## 機能

- **ターミナル**：タブ、任意の位置での分割、検索、ドラッグでの並べ替え。トゥルーカラー、全角文字、入力メソッド。キーワードのハイライト、行番号、タイムスタンプ。内蔵カラースキーム 10 種と `.itermcolors` のインポート。出力エンコーディング、フォント、拡大縮小。シェルの履歴からのコマンド提案とパス補完。tmux / vim / htop でのマウス操作。
- **ローカルシェル**：タイトルバーから既定のシェルをすぐに開き、新規タブメニュー・トレイ・コマンドパレットから検出済みのすべてのシェル（Windows の PowerShell、CMD、Git Bash、WSL。macOS / Linux にインストール済みのシェル）を選べます。
- **コマンド完了通知**：バックグラウンドのタブで終わったコマンドはタブ上に表示されます。0 以外の終了コードは赤色で強調され、所要時間もあわせて示されます。
- **ローカルファイル**：ファイルパネルがターミナルの隣でこのコンピューターのファイルを閲覧・編集でき、AI アシスタントもそれらを読み取り、書き込み、一覧表示し、検索できます。
- **ワークスペース設定**：シェルと作業フォルダー、起動コマンド、環境変数を 1 つの設定として保存し、サイドバーからワンクリックで開けます。
- **AI アシスタント**：ターミナルごとに会話を開き、その出力を読み取ってコマンドを入力します。確認 / 自動承認 / フルアクセスの権限モード。審査モデル、ツール呼び出し上限、タイムアウトを設定でき、画像やファイルを添付できます。
- **エージェント連携**：内蔵アシスタント、ローカル ACP エージェント（Claude Code、Codex、Grok、Gemini CLI など）、MCP と Skill の連携。Claude Code、Codex、OpenCode などの主要な AI ツールをワンクリックでインストールできます。API キーなどの機密情報はローカルの暗号化ストレージに保管し、起動時に自動で開きます（ロック解除は不要）。
- **システム情報**：システムモニターとプロセスパネルが、このコンピューターの CPU、メモリ、ディスク、ネットワーク、プロセスを直接読み取ります。SSH は不要です。
- **補助ツール**：コマンド履歴、スニペット、入力の一斉送信、セッションログ。ショートカットは自由に変更できます。
- **外観**：ライト / ダーク / システムに合わせる、背景画像、半透明、インターフェースの拡大縮小。5 つのインターフェース言語。
- **セキュリティ**：プライバシーモード、ロック解除不要で自動的に開く暗号化された機密情報ストレージ。

## 使い方

```sh
# ソースから実行（Go 1.27.3 が必要。GOTOOLCHAIN で取得可能）
go run .

# データディレクトリを指定
SPARKTERM_DATA_DIR=/tmp/sparkterm-data go run .
```

初回起動ではローカルシェルがそのまま開きます。タイトルバーの **AI アシスタント** ボタン、またはアプリのショートカットで、現在のターミナルの隣にアシスタントパネルを開けます。右側のレールのシステムモニターとプロセス使用率は 2 秒ごとに更新され、パネル内の「更新」で即座に読み取ることもできます。

## ビルドと開発

```sh
# ローカル専用化のテストを確認
go test ./internal/app -run '^TestLocalOnly' -count=1
go vet ./internal/app

# locales/*.json を編集した後に言語カタログを再生成
GOFLAGS=-mod=mod go run github.com/egoist/mygo/cmd/mygo generate

# インストーラーを作成
go tool mygo build -platform windows/amd64 -o dist
```

ローカル専用モードは `main.go` の `app.Platform{LocalOnly: true}` で有効になります。インターフェースのフィルタリングは `internal/app/localmode.go`、`localsidebar.go`、および各エントリーポイントの `localOnly` 分岐に集約されています。

## ライセンス

© 漫客（Manke）。詳細は [LICENSE](LICENSE) を参照してください。SparkTerm はオープンソースプロジェクト `sshyard`（AGPL v3）をベースに開発されており、その上流コードベースはそれぞれのライセンスに従って維持されます。
