package desktop

import (
	"fmt"
	"slices"

	"github.com/egoist/mygo/ui"
	"sshub/internal/library"
)

func (a *app) saveCommandHistory(save func() error, failure string) {
	a.runHistoryWrite(save, func(err error) {
		if err != nil {
			a.actionError = failure + err.Error()
		}
	})
}

func (a *app) runHistoryWrite(save func() error, finish func(error)) {
	if a.historyDone != nil {
		a.actionError = "正在保存本机历史，请稍后重试"
		return
	}
	done := make(chan struct{})
	a.historyDone = done
	go func() {
		err := save()
		close(done)
		a.dispatch(func() {
			a.historyDone = nil
			finish(err)
		})
	}()
}

func (a *app) leftPanel(c *ui.Context) {
	tab := a.activeTab()
	if tab == nil || !tab.online() {
		a.sidebar(c)
		return
	}
	ui.SplitVerticalPercent(c.Key("history-divider"), &a.historySplit, func() { a.sidebar(c) }, func() { a.historyView(c, tab) }).SplitReset(50).Fill()
}

func (a *app) historyProfileExists(p library.Profile) bool {
	return slices.ContainsFunc(a.profiles, func(current library.Profile) bool { return current.ID == p.ID })
}

func (a *app) historyView(c *ui.Context, tab *sessionTab) {
	p, t := tab.profile, c.Theme()
	exists := a.historyProfileExists(p)
	commands := a.store.CommandHistory(p)
	ui.Column(c.Key("command-history")).Label("本机命令历史").Fill().MinHeight(0).MinWidth(0).Clip().Padding(8).Gap(5).Children(func() {
		ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(4).Children(func() {
			ui.Text(c, "本机命令历史").Bold().SingleLine().Grow(1).MinWidth(0)
			ui.Button(c.Key("history-clear"), "清空").Padding(3, 8).Disabled(!exists || a.historyDone != nil || len(commands) == 0).OnClick(func() { a.clearHistory = tab })
		})
		label := commandDestination(p)
		ui.Text(c, label).SingleLine().Tooltip(label).TextColor(t.TextMuted).FontSize(typeSize(c, -2))
		if !exists {
			ui.Text(c, "配置已删除，当前终端不再记录历史。").Wrap().TextColor(t.TextMuted)
			return
		}
		ui.Text(c, fmt.Sprintf("%d / %d · 不记录终端正文输入", len(commands), library.CommandHistoryLimit)).Wrap().FontSize(typeSize(c, -2)).TextColor(t.TextMuted)
		ui.List(c.Key(fmt.Sprintf("command-history-list-%d", tab.key)), nil, len(commands)).ItemKey(func(i int) any { return commands[i] }).Rows(func(row ui.ListRow) {
			text := commands[row.Index]
			r := ui.Box(row.Context.Key(fmt.Sprintf("history-row-%d", row.Index))).Focusable().FillWidth().MinWidth(0).Padding(4, 3).Label(text).Tooltip(text)
			if r.Hovered() {
				r.Background(t.SurfaceHover)
			}
			r.Children(func() { ui.Text(row.Context, text).SingleLine() })
			r.ContextMenu(func(m *ui.Menu) {
				if m.Item("发送到命令栏").ID("history-to-command-bar").Chosen() {
					a.openCommandBar(tab)
					tab.command.text = text
				}
				if m.Item("发送到终端").ID("history-send").Chosen() {
					a.submitCommand(tab, text, false)
				}
				m.Separator()
				if m.Item("删除").ID("history-delete").Danger().Disabled(a.historyDone != nil).Chosen() {
					a.saveCommandHistory(func() error { return a.store.DeleteCommand(p, text) }, "未能删除本机历史：")
				}
			})
		}).Grow(1).FillWidth()
	})
}

func (a *app) clearHistoryDialog(c *ui.Context) {
	if tab := a.clearHistory; tab != nil {
		p, open := tab.profile, true
		if ui.AlertDialog(c.Key("history-clear-confirm"), &open, "清空本机命令历史？", commandDestination(p)+" 的历史及建议将被清空。", "取消", "清空历史") == 1 {
			a.saveCommandHistory(func() error { return a.store.ClearCommandHistory(p) }, "未能清空本机历史：")
		}
		if !open {
			a.clearHistory = nil
		}
	}
}
