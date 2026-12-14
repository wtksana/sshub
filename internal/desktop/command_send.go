package desktop

import (
	"github.com/egoist/mygo/plugins/terminal"
	"sshub/internal/library"
)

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

func (a *app) commandTargetValid(p *commandConfirmation) bool {
	return a.activeTab() == p.tab && a.layout.ActivePane == p.pane &&
		p.tab.attempt == p.attempt && p.tab.term == p.term && p.tab.online()
}

func (a *app) invalidateStaleCommand() {
	if p := a.pendingCommand; p != nil && !a.commandTargetValid(p) {
		a.pendingCommand = nil
	}
}

func (a *app) cancelCommand(p *commandConfirmation) {
	if a.pendingCommand == p {
		a.pendingCommand = nil
	}
}

func (a *app) submitCommand(tab *sessionTab, text string, clearDraft bool) bool {
	p := &commandConfirmation{
		tab: tab, term: tab.term, attempt: tab.attempt, pane: a.layout.ActivePane,
		text: text, skipHistory: tab.command.skipHistory, clearDraft: clearDraft,
	}
	if !a.commandTargetValid(p) || library.ValidateCommand(text) != nil {
		return false
	}
	a.pendingCommand = p
	if tab.command.confirm {
		return false
	}
	return a.sendCommand(p)
}

func (a *app) shouldRecordCommand(p *commandConfirmation) bool {
	return !p.skipHistory && a.historyProfileExists(p.tab.profile)
}

func (a *app) commandHistoryBusy(p *commandConfirmation) bool {
	return a.historyDone != nil && a.shouldRecordCommand(p)
}

func (a *app) confirmCommand(p *commandConfirmation) bool {
	if p == nil || !p.emptyPrompt || a.commandHistoryBusy(p) {
		return false
	}
	return a.sendCommand(p)
}

func (a *app) sendCommand(p *commandConfirmation) bool {
	// Consume only this submission before touching the terminal. A delayed
	// callback must never send twice or dismiss a newer confirmation.
	if a.pendingCommand != p {
		return false
	}
	a.pendingCommand = nil
	if !a.commandTargetValid(p) || library.ValidateCommand(p.text) != nil {
		return false
	}
	record := a.shouldRecordCommand(p)
	if record && a.historyDone != nil {
		a.actionError = "正在保存本机历史，请稍后再发送"
		return false
	}
	// Send queues input to the existing PTY; it does not report execution.
	p.term.Send([]byte(p.text + "\r"))
	if p.clearDraft && p.tab.command.text == p.text {
		p.tab.command.text = ""
	}
	a.terminalFocus = p.tab.key
	if record {
		profile := p.tab.profile
		a.saveCommandHistory(func() error { return a.store.RecordCommand(profile, p.text) }, "命令已提交发送，但本机历史未保存：")
	}
	return true
}
