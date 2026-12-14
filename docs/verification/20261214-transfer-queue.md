# 传输队列 · 2026-12-14

Windows x64，Go 1.27.4，MyGo v0.10.0。使用独立数据目录、本机回环 SSH/SFTP 服务器和临时密钥。任务状态与资源归属见[架构说明](../architecture.md)。

## 真实窗口

```powershell
./scripts/build.ps1 -DebugBuild -OutputDirectory build/transfer-queue
./scripts/verify-sftp-ui.ps1 -SkipBuild -BuildDirectory build/transfer-queue -QueueChecks -RefreshChecks
./scripts/verify-close-confirmation-ui.ps1 -SkipBuild -BuildDirectory build/transfer-queue
```

[传输与刷新专项](../../scripts/verify-sftp-ui.ps1)通过。本机产物位于 `artifacts/sftp-ui/20261214-135108/`。脚本驱动原生上传选择器，通过测试服务器的公钥核对主机指纹，延迟握手与写入以观察中间状态。使用 `-QueueChecks` 时，脚本在验证退出后结束。

- 同名冲突勾选批次选项后取消任务，冲突框关闭。从头重试再次询问，另存后核对原文件和新文件内容，再清除历史。
- 取消执行中的上传，断开测试服务器连接，清空隔离目录中的测试主机记录。重试时可见「等待中」和「正在连接服务器」。分别取消等待任务和主机确认，两次均可再次重试。
- 再次重试时选择「关闭终端并继续传输」。标签立即移除，随后核对指纹，上传成功。检查目标内容、标签及服务器端活动 shell 数为零。
- 已连接时关闭终端并继续上传，核对目标内容。另一笔上传期间发起退出，先返回，再取消传输并退出。进程正常结束，未发布该目标。
- 文件面板导航、路径草稿及隐藏面板后的延迟刷新通过。

[关闭确认专项](../../scripts/verify-close-confirmation-ui.ps1)通过。本机产物位于 `artifacts/close-confirmation-ui/20261214-134758/`。覆盖取消、Esc、单次关闭、记住偏好与重启、设置恢复、保存失败及退出确认。

## 定向测试与静态检查

```powershell
go test -tags mygo_nowebview ./internal/desktop -run 'Test(Transfer|QueuedUploads|ClosingTerminal|FileBrowserTransfer|SessionClose|CommandConfirmation)'
go test -tags mygo_nowebview ./internal/transfer -run 'Test(Cancel|DownloadCancel|DirectoryRoundTrip|DeniedAndDisconnected|RemoteDiskFull)'
go vet -tags mygo_nowebview ./internal/desktop ./internal/transfer ./internal/testssh
go vet -tags 'mygo_nowebview,e2e' ./internal/testssh/cmd
$env:GOFLAGS = '-tags=mygo_nowebview'
go tool mygo vet ./internal/desktop
```

以上检查通过。[队列测试](../../internal/desktop/transfer_queue_test.go)覆盖串行调度、绕过等待连接的任务、容量与历史上限、等待任务释放引用、重复重试、共享握手、连接失败和即时断开、迟到的进度与冲突选择、部分结果及清理错误。[双服务器上传测试](../../internal/desktop/transfers_test.go)核对目标快照和无窗口时的引用释放。[发布回归](../../internal/transfer/publish_test.go)在收到成功发布通知时立即取消，核对结果与文件内容。

容量边界、多任务共用握手、迟到回调、即时断开和清理错误通过 Go 测试覆盖，未在窗口中注入这些时序。窗口认证提示使用主机身份确认，未实测密码或私钥口令提示下的接管。未运行全量回归、性能测试或发行构建。
