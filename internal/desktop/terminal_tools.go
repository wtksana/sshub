package desktop

import (
	"fmt"
	"time"

	"github.com/egoist/mygo/plugins/terminal"
	"github.com/egoist/mygo/ui"
)

func (a *app) zoom(tab *sessionTab, steps int, reset bool) {
	_, saved := a.layout.Locate(tab.key)
	if saved == nil {
		return
	}
	size := saved.FontSize + float32(steps)
	if reset {
		size = float32(a.preferences.FontSize)
	}
	if size < 8 {
		size = 8
	}
	if size > 32 {
		size = 32
	}
	saved.FontSize = size
	if tab.term != nil {
		tab.term.SetFont(terminal.Font{Family: a.preferences.FontFamily, Size: size})
	}
}

func (a *app) openSearch(tab *sessionTab) {
	if tab == nil || tab.term == nil || !a.layout.Activate(tab.key) {
		return
	}
	a.checkCommandConfirmation()
	tab.searchOpen, tab.searchFocus = true, true
}

func (a *app) closeSearch(tab *sessionTab) {
	tab.searchOpen, tab.searchFocus = false, false
	tab.term.EndSearch()
	tab.searchApplied = ""
	a.terminalFocus = tab.key
}

func terminalToolBar(c, key *ui.Context, label string) ui.Element {
	ui.Divider(c)
	return ui.Column(key).Label(label).FillWidth().MinWidth(0).Padding(4, 8).Gap(4).Background(c.Theme().Surface)
}

func (a *app) terminalSearch(c *ui.Context, tab *sessionTab) {
	key := func(s string) *ui.Context { return c.Key(fmt.Sprintf("%s-%d", s, tab.key)) }
	bar := terminalToolBar(c, key("search-bar"), "终端搜索栏")
	bar.Children(func() {
		ui.Row(c).FillWidth().Gap(4).AlignItems(ui.Center).Wrap().Children(func() {
			input := ui.TextInput(key("terminal-query"), &tab.search).Label("搜索终端输出").Placeholder("搜索输出…").Grow(1).MinWidth(80)
			input.OnTextKey(func(k ui.TextKey) bool {
				switch {
				case k.Key == ui.KeyEnter && k.Mods == 0:
					tab.term.SearchNext()
				case k.Key == ui.KeyEnter && k.Mods == ui.Shift:
					tab.term.SearchPrevious()
				case k.Key == ui.KeyEscape && k.Mods == 0:
					a.closeSearch(tab)
				default:
					return false
				}
				return true
			})
			if tab.searchFocus {
				input.Focus()
				tab.searchFocus = false
			}
			if tab.search != tab.searchApplied {
				tab.term.Search(tab.search)
				tab.searchApplied = tab.search
			}
			status := tab.term.SearchStatus()
			if !status.Searching && status.Total > 0 && status.Selected == 0 {
				// Ghostty can retain matches but lose its selection when the pane resizes.
				tab.term.SearchNext()
				status = tab.term.SearchStatus()
			}
			label := "无匹配"
			if status.Searching {
				label = "搜索中…"
				c.After(16 * time.Millisecond)
			} else if status.Total > 0 {
				label = fmt.Sprintf("%d / %d 处匹配", status.Selected, status.Total)
			}
			ui.Text(key("terminal-matches"), label).SingleLine().FontSize(typeSize(c, -2)).TextColor(c.Theme().TextMuted)
			iconButton(key("search-previous"), iconPrevious, "上一处").Tooltip("上一处 · Shift+Enter").OnClick(tab.term.SearchPrevious)
			iconButton(key("search-next"), iconNext, "下一处").Tooltip("下一处 · Enter").OnClick(tab.term.SearchNext)
			iconButton(key("search-close"), iconClose, "关闭搜索").Tooltip("关闭搜索 · Esc").OnClick(func() { a.closeSearch(tab) })
		})
		ui.Text(c, "终端内 Ctrl+Shift+End 回到最新输出").FontSize(typeSize(c, -2)).TextColor(c.Theme().TextMuted).Wrap()
	})
	bar.OnShortcut(0, ui.KeyEscape, func() { a.closeSearch(tab) })
}
