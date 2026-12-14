package desktop

import (
	"strings"
	"testing"

	code "github.com/egoist/mygo/ui/editor"
	"sshub/internal/connection"
)

func TestRemoteEditorSnapshot(t *testing.T) {
	d := &textDocument{path: "/config"}
	original := utf8BOM + "one\r\n二\nend"
	d.load(original)
	if d.content() != original || d.dirty() {
		t.Fatal("changed on open")
	}
	d.state.Buffer.Edit(code.Edit{Start: 0, End: 3, Text: "ONE"})
	sent := d.content()
	if sent != utf8BOM+"ONE\r\n二\nend" {
		t.Fatalf("changed endings: %q", sent)
	}
	d.state.Buffer.Set("new")
	d.saved(sent)
	if !d.dirty() || d.base != sent {
		t.Fatal("later edit marked saved")
	}
	d.state.Buffer.Undo()
	if d.dirty() || d.content() != sent {
		t.Fatal("undo did not return to saved snapshot")
	}
	d.compare("ONE\n二\nend")
	if !strings.Contains(d.conflict.format, "BOM") || !strings.Contains(d.conflict.format, "CRLF 1") {
		t.Fatal(d.conflict.format)
	}
}

func TestRemoteEditorDisconnect(t *testing.T) {
	for _, remote := range []string{"base", "sent", "other"} {
		a := &app{}
		d := &textDocument{tab: &sessionTab{}}
		a.texts.docs = []*textDocument{d}
		d.load("base")
		d.state.Buffer.Set("later")
		canceled := false
		d.op = &textOperation{write: &textWrite{"base", "sent"}, cancel: func() { canceled = true }}
		a.textDisconnected(d.tab)
		if !canceled || d.uncertain == nil || d.op != nil || d.offline() == "" || a.saveText(d, false) {
			t.Fatal("offline state")
		}
		d.checked(remote)
		if d.uncertain != nil || !d.dirty() || d.content() != "later" || (d.conflict != nil) != (remote == "other") || (d.base == "sent") != (remote == "sent") {
			t.Fatal(remote)
		}
	}
}

func TestRemoteEditorCloseScope(t *testing.T) {
	a := &app{}
	first := &textDocument{tab: &sessionTab{key: 1}}
	second := &textDocument{tab: &sessionTab{key: 2}}
	first.load("one")
	first.state.Buffer.Set("changed")
	second.load("two")
	a.texts.docs = []*textDocument{first, second}
	a.texts.active = first
	closed := false
	a.closeSessionFiles(1, func() { closed = true })
	p := a.texts.closing
	if closed || p == nil || !p.prompt || len(p.docs) != 1 {
		t.Fatal("missing prompt")
	}
	p.prompt, p.saving = false, true
	p.versions = map[*textDocument]uint64{first: first.state.Buffer.Version()}
	a.advanceTextClose(nil, nil)
	if closed || a.texts.closing != nil || !first.dirty() {
		t.Fatal("offline save discarded changes")
	}
	a.closeSessionFiles(1, func() { closed = true })
	a.finishTextClose()
	if !closed || len(a.texts.docs) != 1 || a.texts.active != second {
		t.Fatal("closed unrelated file")
	}
}

func TestRemoteEditorLanguages(t *testing.T) {
	for _, name := range []string{"/nginx.conf", "/etc/nginx/conf.d/a.conf", "/etc/nginx/sites-available/default"} {
		if textLanguage(name, "") != nginxLanguage {
			t.Fatal(name)
		}
	}
	if textLanguage("/a.conf", "") != nil || textLanguage("/file.json", "") == nil || textLanguage("/start", "#!/bin/bash\n") == nil {
		t.Fatal("fallback")
	}
	line := "set $name \"中文#text\"; # test"
	tokens, state := nginxTokens(line, 0, nil)
	var found []code.TokenKind
	for _, tok := range tokens {
		if tok.Kind != code.TokenText {
			found = append(found, tok.Kind)
		}
	}
	if state != 0 || len(found) != 4 || found[0] != code.TokenKeyword || found[1] != code.TokenVariable || found[2] != code.TokenString || found[3] != code.TokenComment {
		t.Fatal(tokens)
	}
	_, state = nginxTokens("set $x 'multi", 0, nil)
	tokens, state = nginxTokens("#line'; listen 80;", state, nil)
	if state != 0 || tokens[0].Kind != code.TokenString || tokens[len(tokens)-2].Kind != code.TokenNumber {
		t.Fatal(tokens)
	}
}

func TestRemoteEditorHostChange(t *testing.T) {
	tab := &sessionTab{client: &connection.Client{}, transport: &sharedTransport{}}
	d := &textDocument{tab: tab, target: textTarget(tab), fingerprint: "previous"}
	if d.offline() == "" {
		t.Fatal("changed host permitted")
	}
}
