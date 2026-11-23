package desktop

import (
	"time"

	"github.com/egoist/mygo/ui"
)

func (a *app) view(c *ui.Context) {
	if a.diagnostics != nil {
		a.sampleDiagnostics()
		c.After(time.Second)
	}
	a.focusedTerminal = 0
	t := githubTheme(c.Theme().Dark, a.preferences)
	c.SetTheme(&t)
	for _, tab := range a.tabs {
		if tab.highlight != nil {
			tab.highlight.SetDark(t.Dark)
		}
	}
	c.DisableAnimations()
	c.SetMenuPresentation(ui.PopoverMenus)
	ui.Column(c).Fill().Children(func() {
		a.titlebar(c)
		ui.Divider(c)
		if a.loadError != "" {
			ui.Column(c).Padding(24).Gap(12).Children(func() {
				ui.Text(c, "无法读取连接配置").FontSize(typeSize(c, 5)).Bold()
				ui.Text(c, a.loadError).TextColor(t.Danger).Wrap()
				ui.Text(c, "现有文件未被覆盖。请检查配置文件或关闭占用该目录的实例，然后重试。").Wrap()
				ui.Text(c, a.dir).TextColor(t.TextMuted).Wrap()
				ui.Button(c.Key("retry-load"), "重试读取").OnClick(a.load)
			})
			return
		}
		main := func() {
			if a.hideRight {
				a.center(c)
			} else {
				ui.SplitPercent(c.Key("files-divider"), &a.contentPercent, func() { a.center(c) }, func() { a.files(c) }).SplitReset(66).Fill()
			}
		}
		if a.hideLeft {
			ui.Column(c).Grow(1).FillWidth().Children(main)
		} else {
			ui.Split(c.Key("library-divider"), &a.leftSize, func() { a.leftPanel(c) }, main).SplitReset(260).Grow(1).FillWidth()
		}
	})
	if a.focusedTerminal != a.lastFocusedTerminal {
		if a.focusedTerminal != 0 {
			a.layout.Activate(a.focusedTerminal)
			a.checkCommandConfirmation()
			c.After(time.Millisecond)
		}
		a.lastFocusedTerminal = a.focusedTerminal
	}
	// Menu choices run while a pane is drawn. Change its tree only after all
	// siblings have been drawn, so a merge cannot invalidate that traversal.
	if len(a.layoutActions) > 0 {
		actions := a.layoutActions
		a.layoutActions = nil
		for _, action := range actions {
			action()
			a.checkCommandConfirmation()
		}
		c.After(time.Millisecond)
	}
	if c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyF) {
		a.openSearch(a.activeTab())
	}
	if c.Shortcut(ui.Ctrl, ui.KeyB) {
		a.hideLeft = !a.hideLeft
	}
	if c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyE) {
		a.hideRight = !a.hideRight
	}
	a.editorView(c)
	a.groupDialog(c)
	a.captureLayout()
	a.sessionDialogs(c)
	if !a.confirmQuit && !a.confirmCloseTab {
		a.settingsView(c)
		a.migrationView(c)
		a.fileDialogs(c)
	}
	a.promptView(c)
	a.commandDialog(c)
	a.clearHistoryDialog(c)
	if ui.AlertDialog(c.Key("delete-confirm"), &a.deleting, "删除连接配置？", "将删除“"+a.deleteName+"”的配置及其全部目标的本机命令历史；已打开的终端标签不会关闭。", "取消", "删除配置") == 1 {
		id := a.deleteID
		a.runHistoryWrite(func() error { return a.store.Delete(id) }, func(err error) {
			if err != nil {
				a.actionError = err.Error()
				return
			}
			a.refresh()
			if a.selected == id {
				a.selected = ""
			}
		})
	}
	a.notifications(c)
}
