# 终端工作流验收 · 2026-11-20

使用 Windows x64 调试构建（MyGo v0.10.0）、隔离数据目录和 loopback SSH fixture。

- `verify-workspace-ui.ps1` 通过：多窗格搜索、重复打开、键盘导航、焦点、断线保留；会话收到的字节为完整命令加一个 `CR`，取消、多行草稿、历史右键回填、建议接受和连接断开都没有误发。验证了单次不记入、同目标标签共享、正文直输不记录、清空、空窗格不显示后台历史，以及正文 `Tab`、`↑`、`Ctrl+R` 仍发往 SSH 通道。证据目录 `artifacts/workspace-ui/20261120-125321/`。
- `verify-scrollback-ui.ps1` 通过：在保留的早期输出中命中，关闭搜索后停在该位置；`Ctrl+Shift+End` 单独返回末行。前后截图为 `artifacts/scrollback-ui/20261120-125048/retained-8mib.png` 和 `retained-8mib-latest.png`。
- `verify-library-ui.ps1` 通过。用本机 Windows 原生菜单实测终端正文右键可打开「搜索输出…」和「命令栏…」。
- `library`、`desktop`、`connection`、`workspace` 的相关 Go 测试通过；`library`、`desktop`、fixture 的 Go vet、桌面 MyGo vet 通过。验证了 200 条淘汰及精确去重、重新打开存储、目标隔离、暂停、删除及迁移边界。

MyGo 的组合输入回归通过；未使用 Windows 系统拼音候选窗口复测。未连接真实服务器或用真实 shell 运行命令。按用户要求不做重启冷启动或全新 Windows x64 验收。

## 命令栏交互调整复验

- `verify-workspace-ui.ps1 -SkipBuild -BuildDirectory build/command-bar-refine` 通过：默认记录；点击发送和 `Alt+Enter` 接入同一发送逻辑；确认取消、多行和断线不发送；关闭确认直接发送；两种发送模式都可跳过本机历史；同目标共享、普通回车只回填、清空和原有搜索均通过。中文「复制」「全选」等菜单项在 Windows 窗口中可见。
- 证据：`artifacts/workspace-ui/20261120-140024/command-bar.png` 和 `command-edit-menu.png`，已检查截图。`library`、`desktop` Go 测试及 Go vet、MyGo vet 通过；旧版 `enabled:false` 文档仍可读取既有记录并继续记录新命令。
