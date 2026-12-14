package desktop

import (
	"bytes"
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
	"sshub/internal/connection"
	"sshub/internal/library"
	"sshub/internal/testssh"
	layout "sshub/internal/workspace"
)

func TestQueuedUploadsKeepServerAndPathAfterFocusAndProfileChanges(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	a := &app{workCtx: ctx, layout: layout.New()}
	roots := make([]string, 2)
	for i := range 2 {
		s, err := testssh.Start(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(s.Close)
		roots[i] = s.Root
		client, err := connection.DialContext(ctx, connection.Options{
			Target: "test@" + s.Address(), Auth: "private_key", Identity: s.Identity,
			HostKey: func(_ context.Context, _ string, _ net.Addr, key ssh.PublicKey) error {
				if !bytes.Equal(key.Marshal(), s.Host.PublicKey().Marshal()) {
					return errors.New("unexpected fixture host")
				}
				return nil
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		transport := newTransport(client)
		t.Cleanup(transport.release)
		id, err := a.layout.Add(s.Address())
		if err != nil {
			t.Fatal(err)
		}
		a.tabs = append(a.tabs, &sessionTab{key: id, client: client, transport: transport,
			profile: library.Profile{ID: s.Address(), Name: s.Address()}, files: fileBrowser{path: "/"}})
	}
	source := filepath.Join(t.TempDir(), "中文 上传.txt")
	if err := os.WriteFile(source, []byte("bound to original server and directory"), 0600); err != nil {
		t.Fatal(err)
	}
	first, second := a.tabs[0], a.tabs[1]
	a.layout.Activate(first.key)
	// Keep the worker busy until the focus and profile both change.
	a.queue.current = &transferTask{state: transferCanceling}
	first.jump = &library.Profile{ID: "original"}
	a.upload(first, "/", []string{source})
	first.jump.ID = "changed"
	first.profile = second.profile
	first.files.path = "/changed-after-enqueue"
	a.layout.Activate(second.key)
	if a.activeTab() != second {
		t.Fatal("focus did not switch")
	}
	a.queue.current = nil
	a.scheduleTransfer()
	task := a.queue.current
	select {
	case <-a.queue.done:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if task.transport.refs != 1 {
		t.Fatal("worker leaked a reference without a window")
	}
	want, _ := os.ReadFile(source)
	got, err := os.ReadFile(filepath.Join(roots[0], filepath.Base(source)))
	if err != nil || !bytes.Equal(got, want) {
		t.Fatalf("original server lost queued upload: %q, %v", got, err)
	}
	if _, err := os.Stat(filepath.Join(roots[1], filepath.Base(source))); !os.IsNotExist(err) {
		t.Fatal("focus switch redirected upload to another server", err)
	}
	if task.jump.ID != "original" || task.server == second.profile.Name || task.profile.ID == second.profile.ID || task.request.Destination != "/中文 上传.txt" {
		t.Fatal("queued metadata followed live profile or path")
	}
}
