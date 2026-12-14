package desktop

import (
	"slices"

	"github.com/egoist/mygo/ui"
)

type textClose struct {
	docs           []*textDocument
	after          func()
	prompt, saving bool
	versions       map[*textDocument]uint64
}

func (a *app) closeSessionFiles(key int, after func()) {
	var docs []*textDocument
	for _, d := range a.texts.docs {
		if d.tab.key == key {
			docs = append(docs, d)
		}
	}
	a.closeTexts(docs, after)
}

func (a *app) closeTexts(docs []*textDocument, after func()) {
	if len(docs) == 0 {
		after()
		return
	}
	e := &a.texts
	if e.closing == nil {
		e.closing = &textClose{docs: slices.Clone(docs), after: after}
		a.advanceTextClose(nil, nil)
	}
	if e.closing != nil && e.win != nil {
		e.show(a)
	}
}

func (a *app) advanceTextClose(done *textDocument, err error) {
	e := &a.texts
	p := e.closing
	if p == nil || done != nil && !slices.Contains(p.docs, done) {
		return
	}
	if done != nil && (err != nil || done.conflict != nil || p.saving && done.dirty()) {
		e.active, e.closing = done, nil
		return
	}
	for _, d := range p.docs {
		if d.op != nil && (d.op.write != nil || d.state != nil) {
			return
		}
	}
	for _, d := range p.docs {
		if !d.dirty() {
			continue
		}
		if !p.saving {
			p.prompt = true
			return
		}
		if version, ok := p.versions[d]; !ok || version != d.state.Buffer.Version() {
			e.active, e.closing = d, nil
			return
		}
		if !a.saveText(d, false) {
			e.active, e.closing = d, nil
		}
		return
	}
	a.finishTextClose()
}

func (a *app) finishTextClose() {
	e := &a.texts
	p := e.closing
	e.closing = nil
	for _, d := range p.docs {
		if d.op != nil {
			d.op.cancel()
			d.op = nil
		}
	}
	e.docs = slices.DeleteFunc(e.docs, func(d *textDocument) bool { return slices.Contains(p.docs, d) })
	if !slices.Contains(e.docs, e.active) {
		e.active = nil
		if len(e.docs) > 0 {
			e.active = e.docs[len(e.docs)-1]
			e.active.focus = true
		}
	}
	if len(e.docs) == 0 && e.win != nil {
		w := e.win
		e.win = nil
		// The close may be requested from a render or a native OnClose callback.
		w.Update(w.Destroy)
	} else {
		e.refresh()
	}
	if p.after != nil {
		if a.win == nil {
			p.after()
		} else {
			a.dispatch(p.after)
		}
	}
}

func (a *app) textCloseDialog(c *ui.Context) {
	e := &a.texts
	p := e.closing
	if p == nil {
		return
	}
	if !p.prompt {
		ui.Row(c).Padding(6).Gap(8).Children(func() {
			ui.Text(c, "正在等待保存结果…")
			ui.Button(c.Key("stop-close"), "取消关闭").OnClick(func() { e.closing = nil })
		})
		return
	}
	ui.DialogBase(c.Key("close-files"), &p.prompt, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(0, 0, 0, .35))
		dialogStyle(c, panel, 500)
		ui.Text(c, "保存文件修改？").Bold().FontSize(typeSize(c, 2))
		count := 0
		ui.Scroll(c).MaxHeight(220).Gap(6).Children(func() {
			for _, d := range p.docs {
				if d.dirty() {
					count++
					ui.Text(c, d.target+"  "+d.path).Wrap()
				}
			}
		})
		save := "保存"
		if count > 1 {
			save = "全部保存"
		}
		ui.Row(c).FillWidth().Justify(ui.End).Gap(8).Children(func() {
			ui.Button(c.Key("cancel-close-files"), "取消").OnClick(func() { e.closing = nil })
			ui.Button(c.Key("discard-files"), "不保存").OnClick(a.finishTextClose)
			ui.PrimaryButton(c.Key("save-files"), save).OnClick(func() {
				p.prompt, p.saving = false, true
				p.versions = make(map[*textDocument]uint64)
				for _, d := range p.docs {
					if d.dirty() {
						p.versions[d] = d.state.Buffer.Version()
					}
				}
				a.advanceTextClose(nil, nil)
			})
		})
	})
	if !p.prompt && !p.saving {
		e.closing = nil
	}
}
