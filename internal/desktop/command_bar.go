package desktop

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
	"sshub/internal/library"
)

type commandBar struct {
	open, focus, confirm, skipHistory bool
	text, prefix                      string
	pick                              int
}

type commandConfirmation struct {
	tab                                  *sessionTab
	term                                 *terminal.Terminal
	attempt, pane                        int
	text                                 string
	emptyPrompt, skipHistory, clearDraft bool
}

func (tab *sessionTab) online() bool {
	if tab.term == nil || tab.status != "已连接" {
		return false
	}
	select {
	case <-tab.term.Done():
		return false
	default:
		return true
	}
}

func (a *app) openCommandBar(tab *sessionTab) {
	if tab.online() && a.layout.Activate(tab.key) {
		a.checkCommandConfirmation()
		tab.command.open, tab.command.focus = true, true
	}
}

func (a *app) checkCommandConfirmation() {
	if p := a.sendCommand; p != nil && !a.commandTargetValid(p) {
		a.sendCommand = nil
	}
}

func (a *app) commandTargetValid(p *commandConfirmation) bool {
	return a.activeTab() == p.tab && a.layout.ActivePane == p.pane && p.tab.attempt == p.attempt && p.tab.term == p.term && p.tab.online()
}

func (a *app) submitCommand(tab *sessionTab, text string, clearDraft bool) bool {
	p := &commandConfirmation{
		tab: tab, term: tab.term, attempt: tab.attempt, pane: a.layout.ActivePane,
		text: text, skipHistory: tab.command.skipHistory, clearDraft: clearDraft,
	}
	if !tab.command.confirm {
		return a.sendTerminalCommand(p)
	}
	if a.commandTargetValid(p) && library.ValidateCommand(text) == nil {
		a.sendCommand = p
	}
	return false
}

func (a *app) sendTerminalCommand(p *commandConfirmation) bool {
	if !a.commandTargetValid(p) || library.ValidateCommand(p.text) != nil {
		return false
	}
	profile := p.tab.profile
	record := !p.skipHistory && a.historyProfileExists(profile)
	if record && a.historyDone != nil {
		a.actionError = "正在保存本机历史，请稍后再发送"
		return false
	}
	// Send queues input to the existing PTY; it does not report execution.
	p.term.Send([]byte(p.text + "\r"))
	if p.clearDraft {
		p.tab.command.text = ""
	}
	a.terminalFocus = p.tab.key
	if record {
		a.saveCommandHistory(func() error { return a.store.RecordCommand(profile, p.text) }, "命令已提交发送，但本机历史未保存：")
	}
	return true
}

func (a *app) commandDialog(c *ui.Context) {
	a.checkCommandConfirmation()
	p := a.sendCommand
	if p == nil {
		return
	}
	open := true
	ui.DialogBase(c.Key("command-confirm"), &open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .35))
		dialogStyle(c, panel, 480)
		ui.Text(c, "发送命令到当前终端？").Bold().FontSize(typeSize(c, 2))
		ui.Text(c, commandDestination(p.tab.profile)).Wrap()
		ui.TextArea(c.Key("command-preview"), &p.text).Label("完整命令").ReadOnly(true).FillWidth().MinHeight(84).Height(84)
		ui.Text(c, "请先查看终端。应用无法判断远端是否正在运行程序，也不会清除现有输入。").TextColor(c.Theme().TextMuted).Wrap()
		ui.Checkbox(c.Key("command-empty-prompt"), &p.emptyPrompt, "我确认终端停在空的 shell 提示符")
		ui.Row(c).FillWidth().Gap(8).Justify(ui.End).Wrap().Children(func() {
			ui.Button(c.Key("command-cancel"), "取消").OnClick(func() { a.sendCommand = nil })
			ui.PrimaryButton(c.Key("command-send"), "确认发送").Disabled(!p.emptyPrompt || !p.skipHistory && a.historyDone != nil && a.historyProfileExists(p.tab.profile)).OnClick(func() {
				if a.sendCommand == p && p.emptyPrompt && a.sendTerminalCommand(p) {
					a.sendCommand = nil
				}
			})
		})
	})
	if !open {
		a.sendCommand = nil
	}
}

func commandDestination(p library.Profile) string {
	return p.Name + " · " + p.CommandTarget()
}

func matchingCommands(commands []string, prefix string) []string {
	if library.ValidateCommand(prefix) != nil {
		return nil
	}
	var matches []string
	for _, text := range commands {
		if text != prefix && strings.HasPrefix(text, prefix) {
			matches = append(matches, text)
		}
	}
	return matches
}

func (a *app) commandBarView(c *ui.Context, tab *sessionTab) {
	b := &tab.command
	commands := a.store.CommandHistory(tab.profile)
	key := func(s string) *ui.Context { return c.Key(fmt.Sprintf("command-%s-%d", s, tab.key)) }
	t := c.Theme()
	terminalToolBar(c, key("bar"), "命令栏").Children(func() {
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Children(func() {
			label := commandDestination(tab.profile)
			ui.Text(c, label).SingleLine().Grow(1).MinWidth(0).Tooltip(label)
			iconButton(key("close"), iconClose, "收起命令栏").OnClick(func() {
				b.open = false
				a.terminalFocus = tab.key
			})
		})
		input := ui.TextArea(key("text"), &b.text).Label("命令文本").Placeholder("输入命令；多行仅预览、复制").FillWidth().MinHeight(46).Height(54)
		if b.focus {
			input.Focus()
			b.focus = false
		}
		if b.prefix != b.text {
			b.prefix, b.pick = b.text, -1
		}
		matches := matchingCommands(commands, b.text)
		if b.pick >= len(matches) {
			b.pick = -1
		}
		input.OnTextKey(func(k ui.TextKey) bool {
			if k.Key == ui.KeyEnter && k.Mods == ui.Alt {
				if a.submitCommand(tab, k.Text(), true) {
					k.SetText("")
				}
				return true
			}
			if k.Mods != 0 || (k.Key != ui.KeyDown && k.Key != ui.KeyUp && k.Key != ui.KeyEnter) {
				return false
			}
			prefix := k.Text()
			choices := matchingCommands(a.store.CommandHistory(tab.profile), prefix)
			if len(choices) == 0 {
				return false
			}
			if b.prefix != prefix || b.pick >= len(choices) {
				b.prefix, b.pick = prefix, -1
			}
			switch k.Key {
			case ui.KeyDown:
				b.pick = (b.pick + 1) % len(choices)
			case ui.KeyUp:
				if b.pick <= 0 {
					b.pick = len(choices)
				}
				b.pick--
			case ui.KeyEnter:
				if b.pick < 0 {
					return false
				}
				k.SetText(choices[b.pick])
				b.pick = -1
			}
			return true
		})
		if len(matches) > 0 && input.Focused() {
			label := fmt.Sprintf("%d 条历史建议 · ↑/↓ 选择", len(matches))
			if b.pick >= 0 {
				label = fmt.Sprintf("%d / %d · Enter 填入 · %s", b.pick+1, len(matches), matches[b.pick])
			}
			ui.Text(key("suggestion"), label).SingleLine().Tooltip(label).FontSize(typeSize(c, -2)).TextColor(t.TextMuted)
		}
		err := library.ValidateCommand(b.text)
		ui.Row(c).FillWidth().Gap(12).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Button(key("submit"), "").Label("发送 Alt+回车").Disabled(err != nil || !tab.online()).OnClick(func() { a.submitCommand(tab, b.text, true) }).Children(func() {
				ui.Text(c, "发送").Bold().SingleLine()
				ui.Text(c, "Alt+回车").FontSize(typeSize(c, -2)).TextColor(t.TextMuted).SingleLine()
			})
			ui.Checkbox(key("confirm-send"), &b.confirm, "发送前确认").Tooltip("关闭后直接发送，请先确认终端可以接收命令")
			ui.Checkbox(key("skip-history"), &b.skipHistory, "不记录到历史").Tooltip("发送含敏感参数的命令时可勾选，避免保存到本机")
			if !tab.online() {
				ui.Text(c, "终端未连接").TextColor(t.TextMuted).Wrap()
			} else if err != nil && b.text != "" {
				ui.Text(c, err.Error()).TextColor(t.TextMuted).FontSize(typeSize(c, -2)).Wrap()
			}
		})
	})
}
