<p align="center">
  <img src="docs/icon.svg" width="112" height="112" alt="Muse Hands icon">
</p>

<h1 align="center">Muse Hands</h1>

<p align="center">
  <a href="./README.md">English</a> · <a href="./README.zh.md">简体中文</a> · <a href="./README.ja.md">日本語</a>
</p>

<p align="center">
  <strong>Meta Muse</strong>（および Gemini Web）から手元のPCのファイル読み書き・検索・コマンド実行を行うためのローカル MCP サーバーです。<br>
  <a href="https://github.com/luckfu/gemini-hands"><code>luckfu/gemini-hands</code></a> をフォークし、Meta Muse の OAuth リダイレクト先（<code>*.meta.ai</code>）および日本語 UI/CLI（<code>language=ja</code>）に対応しました。
</p>

## フォーク元の `luckfu/gemini-hands` からの変更点

- **Meta Muse OAuth 対応**: `*.meta.ai`（`https://agent.meta.ai/api/hatch/oauth/callback` 等）の HTTPS リダイレクトを標準許可
- **追加ホスト許可（環境変数）**: `GEMINI_HANDS_OAUTH_ALLOWED_HOSTS` にカンマ区切りで HTTPS ホスト名を指定すると、再ビルドなしで他の OAuth クライアントも許可可能
- **日本語対応 (`ja`)**: CLI / セットアップ TUI / Web コンソール / OAuth 認可画面を日本語表示可能（`language=ja` または `GEMINI_HANDS_LANG=ja`）
- **ビルド済みバイナリ**: [Releases](https://github.com/fact-m-q/muse-hands/releases) から Windows / macOS / Linux 用バイナリを取得できます

## クイックスタート（Windows + Cloudflare Named Tunnel の例）

1. [Releases](https://github.com/fact-m-q/muse-hands/releases) から `gemini-hands-windows-x86_64.exe` をダウンロード（例: `%USERPROFILE%\.local\bin\gemini-hands.exe`）
2. Cloudflare Zero Trust ダッシュボードで Named Tunnel を作成し、Public Hostname を `http://127.0.0.1:7677` に向ける
3. 専用ワークスペースを指定して初期化（トークンは標準入力から安全に渡します）：

```powershell
$gh = "$env:USERPROFILE\.local\bin\gemini-hands.exe"
$ws = Join-Path $env:USERPROFILE 'muse-workspace'
New-Item -ItemType Directory -Force $ws | Out-Null
$s = Read-Host 'Tunnel token' -AsSecureString
([pscredential]::new('cf',$s).GetNetworkCredential().Password) |
  & $gh init --connect cloudflare --public-url 'https://your-host.example.com' --port 7677 --workspace ($ws.Replace('\','/')) --language ja --cf-token-stdin --cf-protocol http2
Remove-Variable s
```

4. サーバーを起動：

```powershell
& "$env:USERPROFILE\.local\bin\gemini-hands.exe" serve
```

5. Meta Muse 側で `https://your-host.example.com/mcp` をカスタムコネクターとして連携し、認可画面で Owner password（確認コマンド: `gemini-hands password`）を入力して承認します。

## 言語切り替え

```bash
# 設定ファイルで日本語に変更
gemini-hands config set language=ja

# または環境変数で一時的に日本語化
GEMINI_HANDS_LANG=ja gemini-hands --help
```

## 公開される主な MCP ツール（17個）

- **ファイル・検索**: `read_file`, `write_file`, `edit_file`, `list_dir`, `grep_search`, `find_by_name`, `code_outline`
- **コマンド・タスク**: `run_command`, `manage_task`
- **Code Mode**: `execute`, `poll_execution`, `cancel_execution`
- **状態・計画**: `session_memory`, `manage_plan`
- **メタ情報**: `workspace_context`, `list_skills`, `server_info`

詳細な仕様・Tailscale Funnel での利用方法・監査ログ・サンドボックスについては [README.md](./README.md)（英語）を参照してください。

## ライセンス

元のリポジトリ（`luckfu/gemini-hands`）のライセンスに従います。詳細は [LICENSE](./LICENSE) を参照してください。
