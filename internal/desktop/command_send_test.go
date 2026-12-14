package desktop

import (
	"testing"

	"github.com/egoist/mygo/plugins/terminal"
	"sshub/internal/library"
	"sshub/internal/transfer"
	layout "sshub/internal/workspace"
)

func commandTabs(t *testing.T) (*app, *sessionTab, *sessionTab) {
	t.Helper()
	p := library.Profile{ID: "same-profile"}
	a := &app{layout: layout.New(), profiles: []library.Profile{p}}
	one, two := a.newTab(0, p), a.newTab(0, p)
	for _, tab := range []*sessionTab{one, two} {
		if !a.addTab(tab) {
			t.Fatal(a.actionError)
		}
		tab.status, tab.term = "已连接", new(terminal.Terminal)
		tab.command = commandBar{confirm: true, skipHistory: true, text: "draft"}
	}
	a.activateTab(one.key)
	return a, one, two
}

func requestCommand(t *testing.T, a *app, tab *sessionTab) *commandConfirmation {
	t.Helper()
	if a.submitCommand(tab, tab.command.text, true) || a.pendingCommand == nil {
		t.Fatal("expected a pending confirmation")
	}
	return a.pendingCommand
}

func TestCommandConfirmationTracksEachAction(t *testing.T) {
	for _, tc := range []struct {
		name string
		act  func(*app, *sessionTab, *sessionTab)
	}{
		{"switch back before redraw", func(a *app, one, two *sessionTab) {
			a.activateTab(two.key)
			a.activateTab(one.key)
		}},
		{"search and command bar", func(a *app, one, two *sessionTab) {
			a.openSearch(two)
			a.openCommandBar(one)
		}},
		{"new tab", func(a *app, one, two *sessionTab) {
			a.addTab(a.newTab(0, one.profile))
		}},
		{"retry in new tab", func(a *app, one, two *sessionTab) {
			p := one.profile
			p.IdentityNeedsReview = true
			task := &transferTask{id: 1, state: transferFailed, tabID: 99, profile: p, request: transfer.Request{Upload: true}}
			a.queue.history = []*transferTask{task}
			a.retryTransfer(task)
		}},
		{"split", func(a *app, one, two *sessionTab) { a.splitPane("horizontal") }},
		{"disconnect and reconnect", func(a *app, one, two *sessionTab) {
			a.disconnect(one)
			one.status, one.term = "已连接", new(terminal.Terminal)
		}},
		{"close", func(a *app, one, two *sessionTab) {
			// The identity-only terminal has no native resources to close.
			one.term = nil
			a.removeTab(one.key)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, one, two := commandTabs(t)
			p := requestCommand(t, a, one)
			p.emptyPrompt = true
			tc.act(a, one, two)
			if a.pendingCommand != nil || a.confirmCommand(p) || one.command.text != "draft" || a.historyDone != nil || a.actionError != "" {
				t.Fatal("old confirmation survived a target change or produced side effects")
			}
		})
	}
}

func TestCommandConfirmationFollowsPaneIdentity(t *testing.T) {
	a, one, two := commandTabs(t)
	a.splitPane("vertical")
	empty := a.layout.ActivePane
	a.activateTab(one.key)
	p := requestCommand(t, a, one)
	a.activatePane(a.layout.ActivePane)
	a.activateTab(one.key)
	a.openSearch(one)
	a.openCommandBar(one)
	two.term = nil
	a.removeTab(two.key)
	if a.pendingCommand != p {
		t.Fatal("unchanged target lost confirmation")
	}
	a.activatePane(empty)
	a.activateTab(one.key)
	if a.pendingCommand != nil {
		t.Fatal("empty pane round trip revived confirmation")
	}
	for _, act := range []func(){a.moveTab, a.mergePane} {
		p = requestCommand(t, a, one)
		act()
		if a.activeTab() != one || a.layout.ActivePane == p.pane || a.pendingCommand != nil {
			t.Fatal("confirmation followed the same terminal into another pane")
		}
	}
}

func TestCommandConfirmationConsumedOnce(t *testing.T) {
	a, one, _ := commandTabs(t)
	old := requestCommand(t, a, one)
	old.emptyPrompt = true
	p := requestCommand(t, a, one)
	a.cancelCommand(old)
	if a.confirmCommand(old) || a.confirmCommand(p) || a.pendingCommand != p || one.command.text != "draft" {
		t.Fatal("late callback affected new confirmation or reused prompt acknowledgement")
	}
	p.emptyPrompt = true
	if !a.confirmCommand(p) || a.pendingCommand != nil || one.command.text != "" || a.terminalFocus != one.key {
		t.Fatal("confirmed command was not submitted")
	}
	one.command.text = "new draft"
	if a.confirmCommand(p) || one.command.text != "new draft" {
		t.Fatal("duplicate confirmation accepted")
	}
	p = requestCommand(t, a, one)
	a.cancelCommand(p)
	p.emptyPrompt = true
	if a.confirmCommand(p) || a.pendingCommand != nil || one.command.text != "new draft" {
		t.Fatal("canceled command was sent")
	}
}

func TestCommandFinalValidation(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*sessionTab, *commandConfirmation)
	}{
		{"attempt", func(tab *sessionTab, _ *commandConfirmation) { tab.attempt++ }},
		{"terminal", func(tab *sessionTab, _ *commandConfirmation) { tab.term = new(terminal.Terminal) }},
		{"offline", func(tab *sessionTab, _ *commandConfirmation) { tab.status = "已断开" }},
		{"invalid text", func(_ *sessionTab, p *commandConfirmation) { p.text = "one\ntwo" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, one, _ := commandTabs(t)
			p := requestCommand(t, a, one)
			p.emptyPrompt = true
			tc.change(one, p)
			if a.confirmCommand(p) || a.pendingCommand != nil || one.command.text != "draft" || a.terminalFocus != 0 {
				t.Fatal("final validation accepted stale or invalid command")
			}
		})
	}
	a, one, two := commandTabs(t)
	for _, confirm := range []bool{true, false} {
		one.command.confirm, two.command.confirm = confirm, confirm
		if a.submitCommand(one, "one\ntwo", true) || a.submitCommand(two, "inactive", false) || a.pendingCommand != nil {
			t.Fatal("invalid command or inactive target accepted")
		}
	}
}

func TestCommandHistoryBusyAndReplay(t *testing.T) {
	a, one, _ := commandTabs(t)
	a.historyDone = make(chan struct{})
	one.command.skipHistory = false
	p := requestCommand(t, a, one)
	p.emptyPrompt = true
	one.command.skipHistory = true
	if a.confirmCommand(p) || a.pendingCommand != p || one.command.text != "draft" || a.actionError != "" {
		t.Fatal("busy confirmation ignored captured history preference")
	}
	a.cancelCommand(p)
	a.submitCommand(one, "replay", false)
	replay := a.pendingCommand
	one.command.skipHistory = false
	replay.emptyPrompt = true
	if replay.text != "replay" || !a.confirmCommand(replay) || one.command.text != "draft" {
		t.Fatal("history replay did not preserve draft or opt-out")
	}
	one.command.confirm = false
	if a.submitCommand(one, "draft", true) || a.pendingCommand != nil || a.actionError == "" || one.command.text != "draft" {
		t.Fatal("busy direct submission was not rejected")
	}
	one.command.skipHistory = true
	if !a.submitCommand(one, "draft", true) || one.command.text != "" || a.pendingCommand != nil {
		t.Fatal("opt-out should not wait for history")
	}
}
