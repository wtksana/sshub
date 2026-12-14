package desktop

import (
	"fmt"
	"path"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) transferView(c *ui.Context) {
	t := c.Theme()
	q := &a.queue
	tasks := append(q.active(), q.history...)
	ui.Row(c).FillWidth().Children(func() {
		ui.Text(c, "传输队列").Bold().Grow(1)
		if len(tasks) > 0 {
			ui.Textf(c, "%d", len(tasks)).FontSize(typeSize(c, -2)).TextColor(t.TextMuted)
		}
		iconButton(c.Key("transfers-menu"), iconMore, "传输队列操作").Menu(func(m *ui.Menu) {
			if m.Item("清除已结束任务").ID("transfers-clear").Disabled(len(q.history) == 0).Chosen() {
				q.clearHistory()
			}
			if m.Item("取消全部传输").ID("transfers-cancel-all").Disabled(!q.canCancel()).Chosen() {
				a.cancelTransfers(0)
			}
		})
	})
	if len(tasks) == 0 {
		ui.Text(c, "暂无传输任务").FontSize(typeSize(c, -1)).TextColor(t.TextMuted).Padding(8, 0)
		return
	}
	ui.Scroll(c.Key("transfer-list")).MaxHeight(220).FillWidth().Gap(8).Children(func() {
		for _, task := range tasks {
			label, direction, icon := path.Base(task.request.Source), "下载", iconDownload
			if task.request.Upload {
				label, direction, icon = filepath.Base(task.request.Source), "上传", iconUpload
			}
			ui.Column(c.Key(fmt.Sprintf("transfer-%d", task.id))).Label("传输任务 "+direction+" "+label).FillWidth().Padding(10).Gap(6).Radius(8).Background(t.Background).Border(1, t.Border).ContextMenu(func(m *ui.Menu) {
				if m.Item("取消传输").ID("transfer-cancel").Disabled(!task.state.canCancel()).Chosen() {
					a.cancelTransfer(task)
				}
				if m.Item("从头重试（必要时重新连接）").ID("transfer-retry").Disabled(!q.canRetry(task)).Chosen() {
					a.retryTransfer(task)
				}
			}).Children(func() {
				ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icon).Size(16, 16).Shrink(0).TextColor(t.TextMuted)
					ui.Text(c, label).Bold().SingleLine().Grow(1).MinWidth(0).Tooltip(label)
					color := t.TextMuted
					switch task.state {
					case transferCompleted:
						color = t.Success
					case transferFailed:
						color = t.Danger
					case transferCanceled:
						color = t.Warning
					}
					if task.err != "" {
						color = t.Danger
					}
					ui.Text(c, task.state.label()).FontSize(typeSize(c, -2)).TextColor(color).Shrink(0).Padding(2, 5).Radius(4).Background(t.Surface)
				})
				if task.pending != nil {
					ui.Text(c, "正在连接服务器").FontSize(typeSize(c, -2)).TextColor(t.TextMuted)
				}
				ui.Text(c, task.server).FontSize(typeSize(c, -2)).TextColor(t.TextMuted).SingleLine()
				ui.Text(c, task.request.Destination).FontSize(typeSize(c, -2)).TextColor(t.TextMuted).SingleLine().Tooltip(task.request.Destination)
				if task.state == transferCompleted && task.progress.Files == 1 && task.progress.Destination != "" && task.progress.Destination != task.request.Destination {
					ui.Text(c, "已保存："+task.progress.Destination).FontSize(typeSize(c, -2)).TextColor(t.TextMuted).Wrap()
				}
				if task.progress.Bytes > 0 || task.progress.Files > 0 || task.progress.Skipped > 0 || task.state == transferCompleted {
					summary := fmt.Sprintf("%s · %d 文件 · %d 跳过", bytesText(task.progress.Bytes), task.progress.Files, task.progress.Skipped)
					if task.state == transferRunning && !task.started.IsZero() {
						summary += " · " + bytesText(int64(float64(task.progress.Bytes)/max(.1, time.Since(task.started).Seconds()))) + "/s"
					}
					ui.Text(c, summary).FontSize(typeSize(c, -2)).TextColor(t.TextMuted).Wrap()
					if task.state == transferRunning && task.progress.CurrentTotal > 0 {
						ui.Progress(c, min(1, float64(task.progress.CurrentBytes)/float64(task.progress.CurrentTotal))).FillWidth().Height(4)
						ui.Text(c, fmt.Sprintf("当前文件 %s · %.0f%%", path.Base(task.progress.Path), float64(task.progress.CurrentBytes)*100/float64(task.progress.CurrentTotal))).FontSize(typeSize(c, -2)).TextColor(t.TextMuted).Wrap()
					}
				}
				if task.err != "" {
					ui.Text(c, task.err).FontSize(typeSize(c, -2)).TextColor(t.Danger).Wrap()
				}
			})
		}
	})
	if a.hasTransfers() {
		c.After(250 * time.Millisecond)
	}
}

func (s transferState) label() string {
	return [...]string{
		transferWaiting: "等待中", transferRunning: "传输中", transferConflicted: "等待处理同名文件", transferCanceling: "取消中",
		transferCompleted: "已完成", transferFailed: "失败", transferCanceled: "已取消",
	}[s]
}
