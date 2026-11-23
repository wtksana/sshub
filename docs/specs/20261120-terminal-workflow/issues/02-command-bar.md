Status: resolved
Type: task

# 增加命令栏

明确确认同一 SSH 终端中的单行发送；多行及非法输入不得发送。

见[规格](../spec.md)。

## Answer

正文原生右键实测可打开命令栏。隔离 SSH 窗口测试验证单行原文只提交一次和一个回车；取消、多行、未确认、断线失效都不发送。单元测试覆盖切换标签和重连代次。见[验证记录](../../../verification/20261120-terminal-workflow.md)。
