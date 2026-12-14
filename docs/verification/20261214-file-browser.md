# 文件面板导航与自动刷新 · 2026-12-14

Windows x64，Go 1.27.4，MyGo v0.10.0 原生调试构建。窗口专项使用独立数据目录、本机回环 SSH / SFTP 服务器和临时密钥。

## 真实窗口

```powershell
./scripts/build.ps1 -DebugBuild -OutputDirectory build/file-browser
./scripts/verify-sftp-ui.ps1 -SkipBuild -BuildDirectory build/file-browser -RefreshChecks
```

[窗口专项脚本](../../scripts/verify-sftp-ui.ps1)通过。最后一次运行的本机产物位于 `artifacts/sftp-ui/20261214-113216/`。新增场景用脚本断言验证，原有截图记录文件列表与排序。

- 用 Windows 文件选择器提交上传，随后跳转到延迟返回的 `/slow`。上传完成时窗口仍在读取目录，最终显示目标目录中的 `arrived.txt`。
- 第二次上传后在路径框输入 `/draft-path`，未按回车。新文件出现在目录列表，路径草稿保持不变。
- 第三次上传中隐藏面板。远端文件发布成功，服务器的 SFTP 通道计数仅增加一次，再次打开面板后列表显示新文件。
- 首次显示才初始化 SFTP、无变化时重新展开、三列排序、目录创建与重命名、权限错误恢复、修改权限和删除确认均通过。

## 状态和静态检查

[文件浏览测试](../../internal/desktop/file_browser_test.go)使用可控时间验证合并窗口、最长等待、读取中补刷与隐藏后恢复，并覆盖跳转乱序、实际路径解析、错误提示保留、手动恢复、旧会话隔离、下载和目录范围过滤。相关文件面板、传输快照、共享连接释放、队列历史和关闭确认测试通过。

```powershell
go test -tags mygo_nowebview ./internal/desktop -run 'Test(File|QueuedUploads|ClosingTerminalKeepsTransferTransport|TransferHistory|SessionClosePreferenceAndTransfers)'
go vet -tags mygo_nowebview ./internal/desktop ./internal/testssh
go vet -tags mygo_nowebview,e2e ./internal/testssh/cmd
$env:GOFLAGS = '-tags=mygo_nowebview'
go tool mygo vet ./internal/desktop
```

Go vet 和 MyGo vet 通过。传输结果无法逐项列出远端目录变更，目录上传和递归删除可能在失败前已写入部分内容，因此按目标父目录和目标子树保守判断。未在窗口中注入部分写入、自动刷新失败或重连乱序。未连接外部服务器，未运行性能测试或发行构建。
