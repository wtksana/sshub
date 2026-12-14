# 日志高亮编译预算 · 2026-12-14

Windows x64，Go 1.27.4，MyGo v0.10.0。使用原生构建标签和隔离数据目录。

## 编译与兼容性

[预设测试](../../internal/highlight/presets_test.go)核对七条预设的顺序、ID、默认浅深色、匹配样本和指令数。按 TRACE、DEBUG、INFO、WARN、ERROR、FATAL、日期时间的顺序，实测为 7、7、6、10、7、13、89，合计 139。校验通过实际编译取得这个值。测试固定当前成本，便于在预设或 Go 编译器变化时发现兼容性差异。

| 自定义指令数 | 总计 | 保存与导入结果 |
| ---: | ---: | --- |
| 884 | 1,023 | 通过 |
| 885 | 1,024 | 通过，全部启用后实际着色正确 |
| 886 | 1,025 | 拒绝，原文件和偏好保持不变 |
| 886，规则停用 | 1,025 | 仍拒绝，已生效规则保持不变 |

[配置测试](../../internal/library/highlight_test.go)覆盖保存、迁移解码、导入预览及提交，检查修改公开预览和取得的快照不会改变提交内容。[桌面测试](../../internal/desktop/highlight_settings_test.go)使用真实高亮流，覆盖乱序预设、临界配置、主题、日期边界、自定义优先级、停用规则的运行成本和编译失败后的原文透传。

```powershell
go test -tags mygo_nowebview ./internal/desktop ./internal/library ./internal/highlight ./internal/connection
go test -tags mygo_nowebview ./internal/desktop ./internal/library ./internal/highlight -run 'Test(PresetCompatibility|HighlightBudgetSaveAndImport|HighlightImportedBudgetAndOutput|HighlightCompilationFailurePreservesTerminalText)'
go vet -tags mygo_nowebview ./internal/highlight ./internal/library ./internal/desktop ./internal/connection
$env:GOFLAGS = '-tags=mygo_nowebview'
go tool mygo vet ./internal/desktop
```

四个受影响包的已有测试通过，随后新增的四个用例单独运行通过。Go vet 与 MyGo vet 通过。

## 原生窗口

```powershell
./scripts/build.ps1 -DebugBuild -OutputDirectory build/highlight-budget
./scripts/verify-highlight-settings-ui.ps1 -SkipBuild -BuildDirectory build/highlight-budget
./scripts/verify-custom-highlight-ui.ps1 -SkipBuild -BuildDirectory build/highlight-budget
```

使用本机临时 SSH 服务器、临时私钥和对应主机公钥。两项专项均通过，每项使用两个会话。首次预设验证因颜色选择器使用中文按钮名中断，修正脚本兼容「红色」和「Red」后完整重跑通过。

- [内置预设专项](../../scripts/verify-highlight-settings-ui.ps1)覆盖设置取消、颜色校验与选择、保存、主题、历史保色、ANSI、搜索、复制、迁移、外部写入冲突、重连及重启。产物在 `artifacts/highlight-settings-ui/20261214-141510/`。
- [自定义规则专项](../../scripts/verify-custom-highlight-ui.ps1)覆盖增删、编辑、排序、失败保护、独立开关、历史、中文搜索与复制、ANSI、导入及重启。产物在 `artifacts/custom-highlight-ui/20261214-141523/`。

复核了保存和重排后的历史输出截图，以及两项 900 × 620、界面字号 20 的设置窗口截图。预算临界值和异常编译用 Go 测试验证，未在窗口注入编译故障。未运行全仓测试、性能测试或发行构建。
