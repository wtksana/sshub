package library

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestValidateCommand(t *testing.T) {
	for _, text := range []string{"echo 中文", " printf '%s' x ", "echo | cat"} {
		if err := ValidateCommand(text); err != nil {
			t.Errorf("rejected %q: %v", text, err)
		}
	}
	for _, text := range []string{" ", "echo x\necho y", "echo x\r", "echo x\t", "echo x\x00", "echo x\x1b", "echo x\x7f", "echo x\u0085", "echo x\u2028", "echo x\u202e", "echo x\u200b", "echo x\u034f", "echo x\ufe0f", "echo x\xff"} {
		if ValidateCommand(text) == nil {
			t.Errorf("allowed %q", text)
		}
	}
}

func TestCommandHistoryIsLocalBoundedAndKeyedByProfileAndDestination(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.Upsert(Profile{Name: "server", Host: "localhost", Port: 22, Username: "tester", Auth: "password"})
	check(err)
	for i := range 201 {
		check(s.RecordCommand(p, fmt.Sprintf("echo %03d", i)))
	}
	check(s.RecordCommand(p, "echo 010"))
	history := s.CommandHistory(p)
	if len(history) != 200 || history[0] != "echo 010" || history[1] != "echo 200" || history[199] != "echo 001" {
		t.Fatalf("incorrect deduplication or eviction: %v", history)
	}
	p.Name, p.Group = "renamed", "group"
	_, err = s.Upsert(p)
	check(err)
	if got := s.CommandHistory(p); !reflect.DeepEqual(got, history) {
		t.Fatal("rename/group changed history")
	}
	old := p
	p.Port, p.Username, p.Host = 2222, "other", "127.0.0.1"
	_, err = s.Upsert(p)
	check(err)
	if got := s.CommandHistory(p); len(got) != 0 {
		t.Fatal("edited target inherited old history")
	}
	check(s.RecordCommand(p, "echo private-history-marker"))
	other := p
	other.ID, other.Name = "", "another profile"
	other, err = s.Upsert(other)
	check(err)
	if got := s.CommandHistory(other); len(got) != 0 {
		t.Fatal("same target inherited another profile's history")
	}
	check(s.MarkUsed(p.ID))
	check(s.SavePreferences(DefaultPreferences()))
	portable, err := s.Export()
	check(err)
	if bytes.Contains(portable, []byte("private-history-marker")) || bytes.Contains(portable, []byte("command_histories")) {
		t.Fatal("export leaked local history")
	}
	check(s.Close())
	s, err = Open(dir)
	check(err)
	defer s.Close()
	if got := s.CommandHistory(p); strings.Join(got, "") != "echo private-history-marker" {
		t.Fatal("history did not survive reopen")
	}
	check(s.ClearCommandHistory(p))
	if got := s.CommandHistory(p); len(got) != 0 {
		t.Fatal("clear preserved history")
	}
	if got := s.CommandHistory(old); !reflect.DeepEqual(got, history) {
		t.Fatal("clear removed a different target's history")
	}
	check(s.Delete(p.ID))
	if got := s.CommandHistory(old); len(got) != 0 {
		t.Fatal("delete kept old target history")
	}
	if s.RecordCommand(old, "stale") == nil {
		t.Fatal("deleted profile could recreate history")
	}
	p.ID = ""
	p, err = s.Upsert(p)
	check(err)
	if got := s.CommandHistory(p); len(got) != 0 {
		t.Fatal("recreated profile inherited history")
	}
}

func TestDeleteCommandPersistsOnlyExactEntryForTarget(t *testing.T) {
	dir := t.TempDir()
	s := openTestStore(t, dir)
	p, err := s.Upsert(profile("server"))
	if err != nil {
		t.Fatal(err)
	}
	other := p
	other.Port++
	for _, entry := range []struct {
		profile Profile
		text    string
	}{{p, "echo x"}, {p, "echo xy"}, {other, "echo x"}} {
		if err := s.RecordCommand(entry.profile, entry.text); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.DeleteCommand(p, "echo x"); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	s = openTestStore(t, dir)
	if got := s.CommandHistory(p); !reflect.DeepEqual(got, []string{"echo xy"}) {
		t.Fatalf("history after deletion: %q", got)
	}
	if got := s.CommandHistory(other); !reflect.DeepEqual(got, []string{"echo x"}) {
		t.Fatalf("deletion affected a different target: %q", got)
	}
}

func TestImportKeepsUnchangedProfileHistoryAndClearsReplacedHistory(t *testing.T) {
	s := openTestStore(t, t.TempDir())
	check := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	keep, err := s.Upsert(profile("keep"))
	check(err)
	replace, err := s.Upsert(profile("replace"))
	check(err)
	for _, p := range []Profile{keep, replace} {
		check(s.RecordCommand(p, "echo local-only"))
	}
	plan, err := s.PreviewImport(bundle(portable("imported-replacement", replace.Name), portable("imported-addition", "added")))
	check(err)
	_, err = s.CommitImport(plan, []ImportDecision{{Mode: "replace"}, {Mode: "add"}}, false)
	check(err)
	if got := s.CommandHistory(keep); !reflect.DeepEqual(got, []string{"echo local-only"}) {
		t.Fatal("migration changed an unrelated profile's history")
	}
	for _, p := range append(s.Profiles(), replace) {
		if p.ID != keep.ID {
			if got := s.CommandHistory(p); len(got) != 0 {
				t.Fatalf("history survived import replacement or entered imported profile %q", p.Name)
			}
		}
	}
}

func TestLegacyDisabledCommandHistoryStillLoadsAndRecords(t *testing.T) {
	dir := t.TempDir()
	old := `{"version":1,"profiles":[{"id":"legacy","name":"Legacy","host":"localhost","port":22,"username":"tester","auth":"password"}],"command_histories":{"legacy":{"enabled":false,"targets":{"tester@localhost:22":["echo old"]}}}}`
	if err := os.WriteFile(filepath.Join(dir, "connections.json"), []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	s := openTestStore(t, dir)
	p := s.Profiles()[0]
	if err := s.RecordCommand(p, "echo new"); err != nil {
		t.Fatal(err)
	}
	if got := s.CommandHistory(p); !reflect.DeepEqual(got, []string{"echo new", "echo old"}) {
		t.Fatalf("history after upgrade: %q", got)
	}
}
