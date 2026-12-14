package desktop

import (
	"fmt"
	"path"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	code "github.com/egoist/mygo/ui/editor"
)

func (e *textWindow) refresh() {
	if e.win != nil {
		e.win.Invalidate()
	}
}

func (e *textWindow) show(a *app) {
	if e.win != nil {
		if e.win.IsMinimized() {
			e.win.Restore()
		}
		e.win.Focus()
		e.refresh()
		return
	}
	bounds := startupWindowBounds(980, 700, mygo.Screen.PrimaryDisplay().WorkArea)
	w := mygo.NewWindow(mygo.WindowOptions{
		Title: "远程文件编辑器 · SSHub", X: bounds.X, Y: bounds.Y, Width: bounds.Width, Height: bounds.Height,
		MinWidth: 480, MinHeight: 340, Hidden: true, Content: ui.View(a.textView),
		TitleBarStyle: mygo.TitleBarHidden, TitleBarHeight: 34, HideWindowButtons: true,
	})
	e.win = w
	w.OnReadyToShow(w.Show)
	w.OnClose(func(ev *mygo.CloseEvent) {
		if e.win == w && len(e.docs) > 0 {
			ev.PreventDefault()
			a.closeTexts(e.docs, nil)
		}
	})
}

var textLanguages = func() []string {
	options := []string{"纯文本", "Nginx"}
	for _, lang := range code.Languages() {
		options = append(options, lang.Name)
	}
	return options
}()

func (a *app) textView(c *ui.Context) {
	e := &a.texts
	if e.active == nil {
		return
	}
	t := githubTheme(c.Theme().Dark, a.preferences)
	c.SetTheme(&t)
	c.DisableAnimations()
	c.SetMenuPresentation(ui.PopoverMenus)
	var closing *textDocument
	ui.Column(c).Fill().Background(t.Background).Children(func() {
		ui.Row(c).FillWidth().Height(34).AlignItems(ui.Center).Children(func() {
			ui.Text(c, "远程文件编辑器").Bold().Padding(0, 10).DragWindow()
			ui.Box(c).Grow(1).Height(34).DragWindow()
			a.windowControls(c, e.win)
		})
		ui.Divider(c)
		height := max(36, t.FontSize+20)
		ui.ScrollHorizontal(c.Key("file-tabs")).FillWidth().Height(height).Background(t.Surface).Children(func() {
			ui.Row(c).Children(func() {
				for _, d := range e.docs {
					active := d == e.active
					name := path.Base(d.path) + " · " + d.tab.profile.Name
					if d.dirty() {
						name = "● " + name
					}
					row := ui.Column(c.Key(fmt.Sprintf("file-tab-%d", d.id))).Height(height)
					if active {
						row.Background(t.Background)
					}
					row.Children(func() {
						ui.Row(c).Grow(1).AlignItems(ui.Center).Children(func() {
							b := ui.ButtonBase(c.Key(fmt.Sprintf("focus-file-%d", d.id))).Label(name).AccessSelected(active).Tooltip(d.target+"  "+d.path).Padding(0, 10).Height(height - 2).Children(func() {
								ui.Text(c, name).MaxWidth(230).SingleLine()
							})
							if active && d.focus {
								b.ScrollIntoView()
							}
							b.OnClick(func() { e.active, d.focus = d, true })
							iconButton(c.Key(fmt.Sprintf("close-file-%d", d.id)), iconClose, "关闭文件 "+path.Base(d.path)).Size(24, 24).OnClick(func() { closing = d })
						})
						if active {
							ui.Box(c).Height(2).FillWidth().Background(t.Accent)
						}
					})
				}
			})
		})
		ui.Divider(c)
		d := e.active
		if e.closing == nil && c.Shortcut(ui.Ctrl, ui.KeyW) {
			closing = d
		}
		ui.Row(c).FillWidth().Padding(6, 10).Gap(8).AlignItems(ui.Center).Children(func() {
			target := d.target + "  " + d.path
			ui.Text(c, target).SingleLine().Grow(1).MinWidth(0).Tooltip(target)
			if d.state == nil || d.conflict != nil {
				return
			}
			lang := d.lang
			ui.Select(c.Key("file-language"), &lang, textLanguages).Label("语法高亮").Width(125)
			if lang != d.lang {
				if lang == "Nginx" {
					d.setLanguage(nginxLanguage)
				} else {
					d.setLanguage(code.LanguageNamed(lang))
				}
			}
			enabled := e.closing == nil && d.offline() == "" && d.op == nil
			if d.uncertain != nil {
				ui.Button(c.Key("verify-save"), "核对远端").Disabled(!enabled).OnClick(func() { a.textIO(d, nil) })
			} else {
				enabled = enabled && d.dirty()
				ui.PrimaryButton(c.Key("save-file"), "保存").Tooltip("Ctrl+S").Disabled(!enabled).OnClick(func() { a.saveText(d, false) })
				if enabled && c.Shortcut(ui.Ctrl, ui.KeyS) {
					a.saveText(d, false)
				}
			}
		})
		ui.Divider(c)
		if reason := d.offline(); reason != "" {
			ui.Text(c, reason).Padding(6, 10).TextColor(t.Warning).Wrap()
		}
		if d.message != "" {
			ui.Text(c, d.message).Padding(6, 10).TextColor(t.Danger).Wrap()
		}
		switch {
		case d.state == nil:
			if d.op != nil {
				ui.Text(c, "正在读取文件…").Padding(12)
			} else {
				ui.Button(c.Key("retry-read"), "重试").Disabled(d.offline() != "").OnClick(func() { a.textIO(d, nil) })
			}
			ui.Spacer(c)
		case d.conflict != nil:
			a.textDiff(c, d)
		default:
			ed := code.View(c.Key(fmt.Sprintf("text-editor-%d", d.id)), d.state).Label("编辑 " + path.Base(d.path)).Grow(1).FillWidth().MinHeight(0)
			if d.focus {
				ed.Focus()
				d.focus = false
			}
			status := "已保存"
			switch {
			case d.op != nil && d.op.write != nil:
				status = "正在保存…"
			case d.op != nil:
				status = "正在核对…"
			case d.uncertain != nil:
				status = "保存结果未知"
			case d.dirty():
				status = "未保存"
			}
			encoding := "UTF-8"
			if strings.HasPrefix(d.base, utf8BOM) {
				encoding += " BOM"
			}
			ui.Row(c).FillWidth().Background(t.Surface).Padding(5, 10).Gap(14).Children(func() {
				ui.Text(c, status).FontSize(typeSize(c, -1))
				ui.Spacer(c)
				ui.Text(c, fmt.Sprintf("第 %d 行", d.state.CursorPos().Line+1)).FontSize(typeSize(c, -1))
				ui.Text(c, encoding).FontSize(typeSize(c, -1))
			})
		}
		a.textCloseDialog(c)
	})
	if closing != nil && e.closing == nil {
		a.closeTexts([]*textDocument{closing}, nil)
	}
}

func (a *app) textDiff(c *ui.Context, d *textDocument) {
	x := d.conflict
	ui.Row(c).FillWidth().Padding(8).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, "远端最新  →  我的修改").Bold().Grow(1)
		ui.Button(c.Key("keep-file"), "返回编辑").OnClick(func() { d.conflict = nil; d.message = ""; d.focus = true })
		ui.Button(c.Key("reload-file"), "放弃修改并重新加载").OnClick(func() { d.load(x.remote) })
		ui.Button(c.Key("overwrite-file"), "覆盖远端").Disabled(d.offline() != "" || a.texts.closing != nil).OnClick(func() { a.saveText(d, true) })
	})
	if x.format != "" {
		ui.Text(c, x.format).Padding(6, 10).Wrap().TextColor(c.Theme().Warning)
	}
	code.DiffView(c.Key(fmt.Sprintf("diff-file-%d", d.id)), &x.diff).Grow(1).FillWidth().MinHeight(0)
}
