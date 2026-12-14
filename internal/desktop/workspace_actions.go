package desktop

import (
	"slices"

	layout "sshub/internal/workspace"
)

// Check each mutation, including consecutive activations before the next frame.
func (a *app) changeLayout(change func(*layout.State)) {
	change(a.layout)
	a.invalidateStaleCommand()
}

func (a *app) activatePane(id int) {
	if a.layout.ActivePane != id {
		a.changeLayout(func(s *layout.State) { s.ActivePane = id })
	}
}

func (a *app) activateTab(id int) bool {
	var ok bool
	a.changeLayout(func(s *layout.State) { ok = s.Activate(id) })
	return ok
}

func (a *app) addTab(tab *sessionTab) bool {
	a.changeLayout(func(s *layout.State) {
		id, err := s.Add(tab.profile.ID)
		if err != nil {
			a.actionError = err.Error()
			return
		}
		tab.key = id
		a.setDefaultFontSize(id)
		a.tabs = append(a.tabs, tab)
	})
	return tab.key != 0
}

func (a *app) removeTab(key int) {
	a.closeSessionFiles(key, func() { a.finishRemoveTab(key) })
}

func (a *app) finishRemoveTab(key int) {
	for _, tab := range a.tabs {
		if tab.key == key {
			if tab.pending == nil || !tab.pending.detached.Load() {
				a.release(tab)
			}
			if tab.term != nil {
				term := tab.term
				go term.Close()
			}
		}
	}
	a.tabs = slices.DeleteFunc(a.tabs, func(v *sessionTab) bool { return v.key == key })
	a.changeLayout(func(s *layout.State) { s.Close(key) })
}

func (a *app) splitPane(axis string) {
	a.changeLayout(func(s *layout.State) {
		if err := s.Split(axis); err != nil {
			a.actionError = err.Error()
		}
	})
}

func (a *app) moveTab() {
	tab := a.activeTab()
	if tab == nil {
		return
	}
	a.changeLayout(func(s *layout.State) {
		panes := s.Panes()
		for i, pane := range panes {
			if pane.ID == s.ActivePane {
				if err := s.Move(tab.key, panes[(i+1)%len(panes)].ID); err != nil {
					a.actionError = err.Error()
					return
				}
				a.terminalFocus = tab.key
				return
			}
		}
	})
}

func (a *app) mergePane() {
	a.changeLayout(func(s *layout.State) { s.Merge() })
}
