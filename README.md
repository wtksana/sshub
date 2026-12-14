# SSHub

轻量的 SSH / SFTP 桌面客户端，基于 [MyGo](https://github.com/egoist/mygo) 原生 UI 和 [Ghostty](https://ghostty.org/) 终端，专注服务器连接与文件管理，无需 WebView。

目前提供 Windows x64 首版候选包。macOS / Linux 客户端尚未实机验收。

## 功能

- **连接管理**：分组、收藏、搜索、最近使用、复制连接及配置导入导出。
- **SSH 认证**：密码、普通／加密私钥、Windows OpenSSH Agent 和单层跳板机。
- **多标签终端**：分屏、终端搜索、字号调整及标签布局恢复。
- **日志高亮**：可设置新终端是否默认开启，也可在当前终端切换；支持日志级别、日期、关键字及正则颜色规则和可选历史缓冲容量。
- **SFTP 文件管理**：目录浏览、排序、权限修改、拖入上传、文件夹传输和任务队列。
- **远程文件编辑** 支持双击打开 UTF-8 文本、多标签编辑、语法高亮和保存冲突对比。
- **外观设置**：GitHub Light / Dark、跟随系统、独立的界面与终端字体设置。
- **本地存储**：主机指纹校验，可选使用 Windows 凭据管理器保存密码与私钥口令。

## 使用

解压完整的 Windows 便携包，运行 `SSHub.exe`；请保留同目录的 `ghostty-vt.dll`，无需安装 Go、Node 或 WebView2。

点击左侧 **+** 添加连接，双击连接项建立会话。连接项和终端标签支持右键操作，顶部按钮切换连接与文件面板。首次连接时需核对服务器指纹。

终端正文右键可搜索输出（`Ctrl+Shift+F`）或打开命令栏。命令栏支持预览多行内容，用「发送」或 `Alt+回车` 提交单行；默认在发送前确认并记录到本机，两项均可在命令栏调整。每个目标保留最近 200 条并提供前缀建议。终端正文的历史与补全仍由远端 shell 处理。详见[终端工作流](docs/specs/20261120-terminal-workflow/spec.md)。

在终端正文右键或按 Ctrl+Shift+H 可切换当前终端的日志高亮，仅影响新增输出。设置中可修改全局默认开关（初始关闭）、共用规则和 2／8／32／64 MiB 历史缓冲。默认开关和缓冲容量仅在新建或重连时生效。

配置默认保存在 `%APPDATA%\SSHub`。安装、升级与迁移说明见 [便携使用说明](docs/portable-readme.md)。

## 开发

需要 Windows x64、PowerShell 7 和 Go 1.27.4；MyGo 版本由 `go.mod` 固定。

在项目根目录启动开发模式，修改代码后自动重新构建并重启：

```powershell
$env:GOFLAGS = '-tags=mygo_nowebview'
go tool mygo dev
```

构建并运行正式版本：

```powershell
./scripts/build.ps1
./scripts/run.ps1
```

输出位于 `build/windows-amd64/`。修改代码后使用正式版本需重新构建；`run.ps1` 只在程序不存在时自动构建。

生成便携 ZIP：

```powershell
./scripts/package.ps1
```

产物位于 `build/releases/`。开发约定和按改动范围验证的方法见 [AGENTS.md](AGENTS.md)。

## 文档

- [项目架构](docs/architecture.md)
- [产品规格](docs/specs/20261116-sshub-v1/spec.md)
- [验收状态](docs/specs/20261116-sshub-v1/acceptance.md)与[剩余验收](docs/verification/remaining-acceptance.md)
- [性能报告](docs/performance/20261116-product.md)
- [第三方组件与许可](docs/third-party/README.md)
