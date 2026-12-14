package connection_test

import (
	"context"
	"errors"
	"golang.org/x/crypto/ssh"
	"net"
	"os"
	"path/filepath"
	"sshub/internal/connection"
	"sshub/internal/testssh"
	"strings"
	"testing"
)

func textServer(t *testing.T, limit int64) (*connection.Files, string) {
	t.Helper()
	s, err := testssh.Start(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	s.WriteLimit = limit
	fingerprint := ssh.FingerprintSHA256(s.Host.PublicKey())
	client, err := connection.DialContext(t.Context(), connection.Options{Target: "test@" + s.Address(), Auth: "private_key", Identity: s.Identity, HostKey: func(_ context.Context, _ string, _ net.Addr, key ssh.PublicKey) error {
		if ssh.FingerprintSHA256(key) != fingerprint {
			return errors.New("unexpected host")
		}
		return nil
	}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(client.Close)
	if client.HostFingerprint() != fingerprint {
		t.Fatal("missing verified fingerprint")
	}
	f, err := client.OpenFiles(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { f.Close() })
	return f, s.Root
}

func TestRemoteTextSave(t *testing.T) {
	f, dir := textServer(t, 0)
	file := filepath.Join(dir, "config")
	write := func(text string) {
		t.Helper()
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	save := func(base, text string) (string, error) { return f.SaveText(t.Context(), "/config", base, text) }
	write("a")
	if got, err := f.ReadText("/config"); err != nil || got != "a" {
		t.Fatal(got, err)
	}
	write("b")
	got, err := save("a", "new")
	if got != "b" || !errors.Is(err, connection.ErrTextChanged) {
		t.Fatal(got, err)
	}
	write("c")
	if got, err = save(got, "new"); got != "c" || !errors.Is(err, connection.ErrTextChanged) {
		t.Fatal(got, err)
	}
	text := "\ufeff中文\r\nother\nend"
	if _, err = save("c", text); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != text {
		t.Fatalf("saved %q: %v", b, err)
	}
	if _, err = save(text, ""); err != nil {
		t.Fatal(err)
	}
	if err = os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if _, err = save("", "new"); err == nil {
		t.Fatal("recreated missing file")
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
}

func TestRemoteTextLimitsAndWriteFailure(t *testing.T) {
	f, dir := textServer(t, 2)
	file := filepath.Join(dir, "config")
	for _, text := range []string{"", "abc", strings.Repeat("x", connection.TextLimit), strings.Repeat("x", connection.TextLimit+1), "a\x00b", "\xff"} {
		if err := os.WriteFile(file, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		got, err := f.ReadText("/config")
		valid := text == "" || text == "abc" || len(text) == connection.TextLimit
		if (err == nil) != valid || valid && got != text {
			t.Fatalf("size %d: %v", len(text), err)
		}
	}
	if err := os.WriteFile(file, []byte("old"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, text := range []string{"new", strings.Repeat("x", connection.TextLimit+1), "a\x00"} {
		if _, err := f.SaveText(t.Context(), "/config", "old", text); err == nil {
			t.Fatal("unexpected success")
		}
	}
	if b, err := os.ReadFile(file); err != nil || string(b) != "old" {
		t.Fatal(string(b), err)
	}
	if entries, err := os.ReadDir(dir); err != nil || len(entries) != 1 {
		t.Fatal(entries, err)
	}
	if _, err := f.ReadText("/"); err == nil {
		t.Fatal("opened directory")
	}
}
