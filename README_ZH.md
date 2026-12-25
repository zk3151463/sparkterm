<p align="left">[English](README.md) · **简体中文** · [繁體中文](README_ZH_TW.md) · [한국어](README_KO.md) · [日本語](README_JA.md)</p>

<p align="center">
  <a href="https://zk3151463.github.io/sparkterm/"><img alt="官网" src="https://img.shields.io/badge/%E5%AE%98%E7%BD%91-zk3151463.github.io%2Fsparkterm-1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm/releases/latest"><img alt="最新版本" src="https://img.shields.io/github/v/release/zk3151463/sparkterm?color=1984FC"></a>
  <a href="https://github.com/zk3151463/sparkterm"><img alt="GitHub" src="https://img.shields.io/badge/GitHub-zk3151463%2Fsparkterm-181717"></a>
  <a href="https://github.com/zk3151463/sparkterm/stargazers"><img alt="Stars" src="https://img.shields.io/github/stars/zk3151463/sparkterm?color=1984FC"></a>
</p>

<h1 align="center">拾光终端 SparkTerm</h1>

**漫客（Manke）出品的、带 AI 助手的本机终端。**

SparkTerm 是一个基于原生 UI 的本地终端，面向你电脑上的 Shell：支持多标签与分屏，并内置一个紧贴在终端旁的 AI 助手——它既能读取终端输出，也能把命令打回终端里执行。无需配置任何远程主机，开箱即用。

© 漫客（Manke）。许可见 [LICENSE](LICENSE)。

## 功能

- **终端**：多标签、任意分屏、搜索、拖动排序；真彩色、宽字符与输入法；关键字高亮、行号、时间戳；十套内置配色并可导入 `.itermcolors`；输出编码、字体与缩放；Shell 历史命令提示与路径补全；tmux / vim / htop 鼠标操作。
- **本地 Shell**：标题栏一键打开默认 Shell；「新建标签」菜单、托盘与命令面板列出全部可用 Shell（Windows 的 PowerShell、CMD、Git Bash、WSL；macOS / Linux 的已安装 Shell）。
- **命令完成提醒**：在后台标签中执行完毕的命令会在标签上提示；非零退出码以红色高亮，并附上命令耗时。
- **本机文件**：文件面板在终端旁浏览与编辑本机文件，AI 助手也可读取、写入、列目录与搜索这些文件。
- **工作区配置**：把 Shell 连同工作目录、启动命令与环境变量保存为一个配置，之后在侧边栏一键打开。
- **AI 助手**：为每个终端开启独立对话，直接读取其输出并键入命令；询问 / 自动审核 / 完全允许三种权限模式；可配置审核模型、工具调用上限与超时；支持粘贴图片和文件作为附件。
- **智能体接入**：内置助手、本机 ACP 智能体（Claude Code、Codex、Grok、Gemini CLI 等）、MCP 与 Skill 接入；可一键安装 Claude Code、Codex、OpenCode 等主流 AI 工具。API Key 等机密使用本地加密存储（启动自动打开，无需解锁）。
- **系统洞察**：系统监控与进程面板直接读取本机 CPU存、磁盘、网络和进程，无需 SSH。
- **辅助工具**：命令历史、快捷指令、广播输入、会话日志；快捷键可自定义。
- **外观**：浅色 / 深色 / 跟随系统、背景图、半透明、界面缩放；五种界面语言。
- **安全**：隐私模式、本地机密加密存储，无需解锁（备份导出仍端到端加密）。

## 使用

```sh
# 从源码运行（需要 Go 1.27.3，可借助 GOTOOLCHAIN 自动下载）
go run .

# 指定数据目录
SPARKTERM_DATA_DIR=/tmp/sparkterm-data go run .
```

首次启动会直接打开本机 Shell。点击标题栏的 **AI 助手** 按钮，或按应用快捷键，即可在当前终端旁打开助手面板。右侧工具条的系统监控与进程占用每 2 秒刷新一次，也可以点面板里的「刷新」立即读取。

## 构建与开发

```sh
# 验证本地化改造涉及的测试
go test ./internal/app -run '^TestLocalOnly' -count=1
go vet ./internal/app

# 修改 locales/*.json 后重新生成多语言目录
GOFLAGS=-mod=mod go run github.com/egoist/mygo/cmd/mygo generate

# 打包安装包
go tool mygo build -platform windows/amd64 -o dist
```

本地终端模式由 `main.go` 中的 `app.Platform{LocalOnly: true}` 开启；界面过滤集中在 `internal/app/localmode.go`、`localsidebar.go` 与各入口函数的 `localOnly` 分支。

## 协议

© 漫客（Manke）。详见 [LICENSE](LICENSE)。SparkTerm 基于开源项目 `sshyard`（AGPL v3）开发，其上游代码库仍遵循其自身许可证。
