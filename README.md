<p align="left"><strong>English</strong> · <a href="README_ZH.md">简体中文</a> · <a href="README_ZH_TW.md">繁體中文</a> · <a href="README_KO.md">한국어</a> · <a href="README_JA.md">日本語</a></p>

<p align="center">
  <a href="https://zk3151463.github.io/sparkterm/"><img alt="Website" src="https://img.shields.io/badge/Website-zk3151463.github.io/sparkterm-1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm/releases/latest"><img alt="Latest release" src="https://img.shields.io/github/v/release/zk3151463/sparkterm?color=1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-zk3151463%2Fsparkterm-181717"></a>
  <a href="https://github.com/zk3151463/sparkterm/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/zk3151463/sparkterm?color=1984FC"></a>
</p>

<h1 align="center">SparkTerm · 拾光终端</h1>

**A local terminal with an AI assistant, from 漫客 (Manke).**

SparkTerm is a fast, native UI terminal for the shells on your own machine, with tabs and split panes, and an AI assistant that sits next to your terminal so it can read what it prints and type commands back. No remote hosts to set up: it just works with what is already on your computer.

© 漫客 (Manke). Licensed under the terms in [LICENSE](LICENSE).

## Features

- **Terminal**: tabs, arbitrary splits, search, drag to reorder; truecolor, wide characters and IME; keyword highlighting, line numbers, timestamps; ten built-in color schemes plus `.itermcolors` import; per-terminal encoding, fonts and zoom; shell history and path completion; mouse support for tmux / vim / htop.
- **Local shells**: open your default shell from the title bar, or any detected shell (PowerShell, CMD, Git Bash, WSL on Windows; the installed shells on macOS / Linux) from the new-tab menu, tray or command palette.
- **Command completion**: a command that finishes in a background tab is reported on its tab; a non-zero exit code is shown in red, together with how long the command ran.
- **Local files**: a file panel browses and edits this computer's files beside a terminal, and the AI assistant can read, write, list and search them.
- **Profiles**: save a shell with its working directory, startup command and environment variables, then open it from the sidebar in one click.
- **AI assistant**: a conversation per terminal that reads its output and types commands into it; ask / auto-approve / full-access permission modes; configurable review model, tool-call limits and timeouts; image and file attachments.
- **Agents & integrations**: built-in assistant, local ACP agents (Claude Code, Codex, Grok, Gemini CLI, ...), MCP and Skill integration; install popular AI tools such as Claude Code, Codex and OpenCode in one click. API keys and other secrets kept in local encrypted storage (opened automatically, no unlock step).
- **System insight**: the system monitor and process panels read this computer's CPU, memory, disks, network and processes directly — no SSH needed.
- **Tools**: command history, snippets, broadcast input, session logs; customizable shortcuts.
- **Appearance**: light, dark or system theme, background image, translucency, UI zoom; five interface languages.
- **Security**: privacy mode, encrypted local secret storage opened automatically without an unlock step (backup exports remain end-to-end encrypted).

## Usage

```sh
# Run from source (Go 1.27.3; GOTOOLCHAIN can fetch it)
go run .

# Keep data in a separate folder
SPARKTERM_DATA_DIR=/tmp/sparkterm-data go run .
```

A local shell opens on first launch. Click the **AI Assistant** button in the title bar (or use its shortcut) to open an assistant beside the current terminal. The rail's monitor and process panels refresh every 2 seconds, with a Refresh button for an immediate read.

## Build & develop

```sh
# Verify the core behavior
go test ./internal/app -run '^TestLocalOnly' -count=1
go vet ./internal/app

# Regenerate the locale catalogs after editing locales/*.json
GOFLAGS=-mod=mod go run github.com/egoist/mygo/cmd/mygo generate

# Package an installer
go tool mygo build -platform windows/amd64 -o dist
```

Local-only mode is enabled by `app.Platform{LocalOnly: true}` in `main.go`. The interface filtering lives in `internal/app/localmode.go`, `localsidebar.go` and the `localOnly` branches of the entry points.

## License

© 漫客 (Manke). See [LICENSE](LICENSE). SparkTerm is derived from the open-source `sshyard` project (AGPL v3); that project's upstream codebase remains under its own license.
