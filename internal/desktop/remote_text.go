package desktop

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/egoist/mygo"
	code "github.com/egoist/mygo/ui/editor"
	"sshub/internal/connection"
)

const utf8BOM = "\ufeff"

type textWindow struct {
	win     *mygo.Window
	docs    []*textDocument
	active  *textDocument
	nextID  int
	closing *textClose
}

type textDocument struct {
	id                        int
	tab                       *sessionTab
	path, target, fingerprint string
	state                     *code.State
	base, lang                string
	focus                     bool
	message                   string
	op                        *textOperation
	uncertain                 *textWrite
	conflict                  *textConflict
	// MarkSaved can only mark the current editor version, not an older snapshot.
	savedBehind     bool
	comparedVersion uint64
}

type textOperation struct {
	cancel context.CancelFunc
	write  *textWrite
}

type textWrite struct {
	expected, text string
}

type textConflict struct {
	remote string
	format string
	diff   code.DiffState
}

func textTarget(tab *sessionTab) string {
	p := tab.profile
	return fmt.Sprintf("%s@%s:%d", p.Username, p.Host, p.Port)
}

func (d *textDocument) offline() string {
	if d.tab.transport == nil || d.tab.client == nil {
		return "已断开，重连后可保存"
	}
	if d.target != textTarget(d.tab) || d.fingerprint == "" || d.fingerprint != d.tab.client.HostFingerprint() {
		return "连接目标或主机指纹已变，已禁止写回"
	}
	return ""
}

func (d *textDocument) load(raw string) {
	text := strings.TrimPrefix(raw, utf8BOM)
	if d.state == nil {
		d.state = &code.State{Buffer: code.NewBuffer(text)}
		d.setLanguage(textLanguage(d.path, text))
	} else {
		d.state.Buffer.Reset(text)
	}
	d.base, d.message, d.focus, d.savedBehind = raw, "", true, false
	d.uncertain, d.conflict = nil, nil
}

func (d *textDocument) content() string {
	var out strings.Builder
	if strings.HasPrefix(d.base, utf8BOM) {
		out.WriteString(utf8BOM)
	}
	d.state.Buffer.Snapshot().WriteTo(&out)
	return out.String()
}

func (d *textDocument) dirty() bool {
	if d.state == nil {
		return false
	}
	if d.uncertain != nil {
		return true
	}
	if d.savedBehind {
		if d.comparedVersion == d.state.Buffer.Version() {
			return true
		}
		d.comparedVersion = d.state.Buffer.Version()
		if d.state.Buffer.Len() > connection.TextLimit || d.content() != d.base {
			return true
		}
		d.state.Buffer.MarkSaved()
		d.savedBehind = false
	}
	return d.state.Buffer.Modified()
}

func (d *textDocument) saved(text string) {
	d.base, d.uncertain, d.conflict, d.message = text, nil, nil, ""
	d.savedBehind = d.state.Buffer.Len() > connection.TextLimit || d.content() != text
	d.comparedVersion = d.state.Buffer.Version()
	if !d.savedBehind {
		d.state.Buffer.MarkSaved()
	}
}

func (d *textDocument) compare(remote string) {
	old := code.NewBuffer(strings.TrimPrefix(remote, utf8BOM))
	old.SetLanguage(d.state.Buffer.Language())
	d.conflict = &textConflict{remote: remote, diff: code.DiffState{Old: old, New: d.state.Buffer}}
	if old.String() == d.state.Buffer.String() {
		d.conflict.format = "远端 " + textFormat(remote) + "  ·  我的修改 " + textFormat(d.content())
	}
}

func textFormat(raw string) string {
	format := "UTF-8"
	if strings.HasPrefix(raw, utf8BOM) {
		format += " BOM"
	}
	pairs := strings.Count(raw, "\r\n")
	return fmt.Sprintf("%s，LF %d / CRLF %d / CR %d", format, strings.Count(raw, "\n")-pairs, pairs, strings.Count(raw, "\r")-pairs)
}

func (d *textDocument) checked(remote string) {
	if d.state == nil {
		d.load(remote)
		return
	}
	if w := d.uncertain; w != nil {
		d.uncertain = nil
		if remote == w.text {
			d.saved(remote)
			return
		}
		if remote == w.expected && remote == d.base {
			d.message = "上次保存未写入，请确认后重试"
			return
		}
	}
	if remote != d.base {
		d.compare(remote)
	}
}

func (a *app) openText(tab *sessionTab, target string) {
	e := &a.texts
	if tab.transport == nil || tab.client == nil {
		return
	}
	if e.closing != nil {
		e.show(a)
		return
	}
	for _, d := range e.docs {
		if d.tab == tab && d.path == target {
			e.active, d.focus = d, true
			if d.state == nil && d.op == nil {
				a.textIO(d, nil)
			}
			e.show(a)
			return
		}
	}
	e.nextID++
	d := &textDocument{id: e.nextID, tab: tab, path: target, target: textTarget(tab), fingerprint: tab.client.HostFingerprint()}
	e.active = d
	e.docs = append(e.docs, d)
	e.show(a)
	a.textIO(d, nil)
}

func (a *app) saveText(d *textDocument, overwrite bool) bool {
	if d.op != nil || d.state == nil || d.offline() != "" || d.uncertain != nil {
		return false
	}
	for _, other := range a.texts.docs {
		if other.op != nil && other.op.write != nil && other.path == d.path && other.target == d.target && other.fingerprint == d.fingerprint {
			d.message = "另一个文件标签正在保存此文件，请稍后重试"
			return false
		}
	}
	expected := d.base
	if d.conflict != nil {
		if !overwrite {
			return false
		}
		expected = d.conflict.remote
	}
	if d.state.Buffer.Len() > connection.TextLimit {
		d.message = connection.ErrTextTooLarge.Error()
		return false
	}
	w := &textWrite{expected: expected, text: d.content()}
	if len(w.text) > connection.TextLimit {
		d.message = connection.ErrTextTooLarge.Error()
		return false
	}
	d.conflict = nil
	d.focus = true
	return a.textIO(d, w)
}

func (a *app) textIO(d *textDocument, write *textWrite) bool {
	tr := d.tab.transport
	if d.op != nil || d.offline() != "" || !tr.retain() {
		return false
	}
	ctx, cancel := context.WithTimeout(a.workCtx, 30*time.Second)
	op := &textOperation{cancel: cancel, write: write}
	d.op, d.message = op, ""
	target := d.path
	go func() {
		defer tr.release()
		defer cancel()
		var remote string
		files, err := tr.client.OpenFiles(ctx)
		if err == nil {
			if write == nil {
				remote, err = files.ReadText(target)
			} else {
				remote, err = files.SaveText(ctx, target, write.expected, write.text)
			}
			files.Close()
		}
		a.dispatch(func() {
			if d.op != op || d.tab.transport != tr {
				return
			}
			d.op = nil
			switch {
			case errors.Is(err, connection.ErrTextChanged):
				d.compare(remote)
				d.message = err.Error()
			case err != nil:
				d.message = err.Error()
				if errors.Is(err, connection.ErrSaveUnknown) {
					d.uncertain = write
				}
			case write != nil:
				d.saved(write.text)
				d.tab.filesChanged(tr, fileChange{target: target}, time.Now())
			default:
				d.checked(remote)
			}
			a.advanceTextClose(d, err)
			a.texts.refresh()
		})
	}()
	return true
}

func (a *app) textDisconnected(tab *sessionTab) {
	for _, d := range a.texts.docs {
		if d.tab != tab {
			continue
		}
		if d.op != nil {
			if d.op.write != nil {
				d.uncertain = d.op.write
			}
			d.op.cancel()
			d.op = nil
		}
		d.conflict = nil
		if a.texts.closing != nil && slices.Contains(a.texts.closing.docs, d) {
			a.texts.closing = nil
		}
	}
	a.texts.refresh()
}

func (a *app) textReconnected(tab *sessionTab) {
	for _, d := range a.texts.docs {
		if d.tab == tab && d.offline() == "" {
			a.textIO(d, nil)
		}
	}
	a.texts.refresh()
}
