package desktop

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"
)

func TestFileBrowserNavigationWins(t *testing.T) {
	now := time.Unix(100, 0)
	f := fileBrowser{path: "/a", input: "/b"}
	first := f.navigate("/b")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	f.cancel = cancel
	f.changed(fileChange{target: "/a/new"}, now)
	if next, wait := f.visible(now.Add(time.Second)); next != nil || wait != 0 || ctx.Err() != nil {
		t.Fatal("background update preempted navigation")
	}
	f.input = "/alias"
	last := f.navigate("/alias")
	if ctx.Err() == nil {
		t.Fatal("explicit navigation did not cancel superseded request")
	}
	f.changed(fileChange{target: "/c/new"}, now)
	f.finish(first, "/b", nil, nil)
	if !f.loading || f.path != "/a" {
		t.Fatal("stale response replaced active request")
	}
	f.finish(last, "/c", nil, nil)
	if f.input != "/c" || f.path != "/c" {
		t.Fatal("last navigation did not adopt canonical directory")
	}
	read, _ := f.visible(now.Add(time.Second))
	if read == nil || read.target != "/c" {
		t.Fatal("lost changes to the resolved destination")
	}
	next := f.navigate("/d")
	f.finish(next, "/d", nil, nil)
	f.finish(read, "/c", nil, context.Canceled)
	if again, _ := f.visible(now.Add(2 * time.Second)); again != nil || f.path != "/d" || f.refreshErr != "" {
		t.Fatal("old refresh crossed into a new directory")
	}
}

func TestFileBrowserFailureAndDraft(t *testing.T) {
	now := time.Unix(100, 0)
	info, err := os.Stat(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := fileBrowser{path: "/a", input: "/denied", entries: []os.FileInfo{info}}
	read := f.navigate("/denied")
	f.changed(fileChange{target: "/a/new"}, now)
	f.finish(read, "", nil, os.ErrPermission)
	if f.input != "/a" || len(f.displayEntries()) != 1 || !strings.Contains(f.err, "/denied") {
		t.Fatal("failed navigation lost previous listing or target")
	}
	f.input = "/draft"
	read, _ = f.visible(now.Add(time.Second))
	if read == nil || read.target != "/a" {
		t.Fatal("lost pending update for previous directory")
	}
	f.finish(read, "/a", nil, nil)
	if f.input != "/draft" || !strings.Contains(f.err, "/denied") || len(f.displayEntries()) != 0 {
		t.Fatal("refresh must update rows only")
	}
	f.changed(fileChange{target: "/a/other"}, now)
	read, _ = f.visible(now.Add(time.Second))
	f.finish(read, "", nil, os.ErrPermission)
	f.changed(fileChange{target: "/a/other"}, now)
	if next, wait := f.visible(now.Add(time.Hour)); next != nil || wait != 0 || f.refreshErr == "" || f.err == "" || f.input != "/draft" || f.path != "/a" {
		t.Fatal("refresh failed to preserve errors and draft or retried automatically")
	}
	manual := f.refresh()
	if manual == nil || f.refresh() != nil || f.err != "" || f.refreshErr != "" {
		t.Fatal("manual refresh did not recover or issued a duplicate")
	}
	f.finish(manual, "/a", []os.FileInfo{info}, nil)
	if next, _ := f.visible(now.Add(time.Hour)); next != nil || len(f.displayEntries()) != 1 {
		t.Fatal("manual refresh did not consume prior changes")
	}
}

func TestFileBrowserCoalescesVisibleChanges(t *testing.T) {
	now := time.Unix(100, 0)
	f := fileBrowser{path: "/a"}
	change := fileChange{target: "/a/file"}
	for i := 0; i < 10; i++ {
		at := now.Add(time.Duration(i) * 100 * time.Millisecond)
		f.changed(change, at)
		if read, wait := f.visible(at); read != nil || wait != min(250*time.Millisecond, now.Add(time.Second).Sub(at)) {
			t.Fatalf("unexpected debounce at %d, wait %v", i, wait)
		}
	}
	read, _ := f.visible(now.Add(time.Second))
	if read == nil || read.target != "/a" {
		t.Fatal("continuous updates starved refresh")
	}
	f.changed(change, now.Add(1100*time.Millisecond))
	if extra, _ := f.visible(now.Add(1200 * time.Millisecond)); extra != nil {
		t.Fatal("concurrent refresh")
	}
	f.finish(read, "/a", nil, nil)
	if early, wait := f.visible(now.Add(1200 * time.Millisecond)); early != nil || wait != 150*time.Millisecond {
		t.Fatal("follow-up did not retain change time")
	}
	next, _ := f.visible(now.Add(1350 * time.Millisecond))
	if next == nil {
		t.Fatal("missing final refresh")
	}
	f.finish(next, "/a", nil, nil)
	if extra, wait := f.visible(now.Add(time.Hour)); extra != nil || wait != 0 {
		t.Fatal("unnecessary final refresh")
	}
}

func TestFileBrowserChangeScopeAndSession(t *testing.T) {
	now := time.Unix(100, 0)
	old := &sharedTransport{}
	tab := &sessionTab{transport: old}
	first, _ := tab.files.visible(now)
	tab.files.reset()
	tab.transport = &sharedTransport{}
	tab.files.finish(first, "/stale", nil, nil)
	tab.filesChanged(old, fileChange{}, now)
	if tab.files.path != "" || tab.files.loading {
		t.Fatal("old session initialized the new browser")
	}
	initial, _ := tab.files.visible(now)
	tab.files.finish(initial, "/upload/sub", nil, nil)
	tab.filesChanged(old, fileChange{}, now)
	for _, change := range []fileChange{{target: "/upload"}, {target: "/uploads", tree: true}, {target: "/other/file"}} {
		tab.filesChanged(tab.transport, change, now)
	}
	if read, wait := tab.files.visible(now.Add(time.Hour)); read != nil || wait != 0 {
		t.Fatal("unrelated or stale change refreshed directory")
	}
	for _, change := range []fileChange{{target: "/upload", tree: true}, {target: "/upload/sub", tree: true}, {target: "/upload/sub/file"}, {}} {
		tab.filesChanged(tab.transport, change, now)
		tab.filesChanged(tab.transport, change, now)
		if tab.files.loading {
			t.Fatal("background session read before it became visible")
		}
		read, _ := tab.files.visible(now.Add(time.Hour))
		if read == nil || read.target != "/upload/sub" {
			t.Fatalf("reopening missed affected directory for %+v", change)
		}
		tab.files.finish(read, read.target, nil, nil)
		if extra, _ := tab.files.visible(now.Add(time.Hour)); extra != nil {
			t.Fatal("background events were not merged")
		}
	}
}

func TestFileBrowserTransferNotifications(t *testing.T) {
	tab := &sessionTab{key: 1, transport: &sharedTransport{}, files: fileBrowser{path: "/dir"}}
	a := &app{tabs: []*sessionTab{tab}}
	task := &transferTask{tabID: tab.key, transport: tab.transport}
	task.request.Destination = "/dir/item"
	a.transferChangedFiles(task)
	task.request.Upload = true
	task.request.Destination = "/other/item"
	a.transferChangedFiles(task)
	task.request.Destination = "/dir/item"
	tab.transport = &sharedTransport{}
	a.transferChangedFiles(task)
	if next, wait := tab.files.visible(time.Now().Add(time.Hour)); next != nil || wait != 0 {
		t.Fatal("download, unrelated upload or old session triggered refresh")
	}
	task.transport = tab.transport
	a.transferChangedFiles(task)
	if next, _ := tab.files.visible(time.Now().Add(time.Hour)); next == nil || next.target != "/dir" {
		t.Fatal("current upload did not refresh the destination directory")
	}
}
