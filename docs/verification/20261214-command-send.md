# 命令栏发送确认 · 2026-12-14

Windows x64，Go 1.27.4，MyGo v0.10.0。沿用 [ADR 0003](../adr/0003-send-command-bar-to-current-terminal.md) 的显式发送约束。

## 真实窗口

```powershell
./scripts/build.ps1 -DebugBuild -OutputDirectory build/command-send
./scripts/verify-workspace-ui.ps1 -SkipBuild -BuildDirectory build/command-send
```

[窗口专项](../../scripts/verify-workspace-ui.ps1)通过。使用隔离数据目录和两个本机回环 SSH 测试服务器，本机产物位于 `artifacts/workspace-ui/20261214-115336/`。

- 对照测试服务器收到的输入，验证命令栏和历史重发每次只发送所选单行和一个回车。确认取消、多行文本、仅回填和断线均未额外发送。
- 勾选空提示符确认后取消，再次提交需要重新勾选。勾选后断线，旧弹窗消失。原标签重连后草稿仍在，未进入历史，重新提交仍需确认。
- 直接发送、跳过历史、历史重发保留草稿、同配置多标签、分屏与合并、布局恢复和外部修改保护通过。脚本故意修改布局文件，应用报告保存失败并保留外部修改。

## 状态测试与静态检查

```powershell
go test -tags mygo_nowebview ./internal/desktop -run 'Test(Command|MatchingCommands|RestartRestores|BadLayout|SessionClose|DefaultFont|QuickGroup|QueuedUploads|ImportReplacement|ClosingTerminal|FileBrowserTransfer)' -count=1
go vet -tags mygo_nowebview ./internal/desktop
$env:GOFLAGS = '-tags=mygo_nowebview'
go tool mygo vet ./internal/desktop
```

以上检查通过。[发送测试](../../internal/desktop/command_send_test.go)直接调用桌面端布局操作，覆盖同帧切走再返回、重复激活、空窗格、移动、合并、新建与关闭标签、传输重试创建标签和会话变化。另覆盖过期确认和取消回调、重复确认、文本复核、历史写入忙及跳过记录。

同帧切换、弹窗延迟回调和历史写入忙通过 Go 测试验证，未在原生窗口注入这些时序。窗口检查只核对测试服务器接收的字节，不判断远端命令执行结果。未连接外部服务器，未运行性能测试或发行构建。
