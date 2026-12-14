package desktop

import (
	"context"
	"fmt"
	"os"
	"path"
	"strings"
	"time"
)

const (
	fileRefreshDelay   = 250 * time.Millisecond
	fileRefreshMaxWait = time.Second
)

type fileBrowser struct {
	path, input, err string
	refreshErr       string
	entries, ordered []os.FileInfo
	sort             fileSort
	tableWidth       float32
	loading          bool
	generation       int
	cancel           context.CancelFunc
	pending          fileRefresh
	// RealPath is only known on success. Changes after the read started
	// may also affect its result, even when the target was an alias.
	duringRead []timedChange
}

type fileChange struct {
	target string
	tree   bool
}

type timedChange struct {
	fileChange
	at time.Time
}

func (tab *sessionTab) filesChanged(owner *sharedTransport, change fileChange, now time.Time) {
	if owner != nil && tab.transport == owner {
		tab.files.changed(change, now)
	}
}

func (change fileChange) affects(dir string) bool {
	if !path.IsAbs(change.target) {
		return true
	}
	return path.Dir(change.target) == dir || change.tree &&
		(dir == change.target || strings.HasPrefix(dir, change.target+"/"))
}

type fileRefresh struct {
	first, due time.Time
}

func (r *fileRefresh) mark(now time.Time) {
	if r.first.IsZero() {
		r.first = now
	}
	r.due = now.Add(fileRefreshDelay)
	if limit := r.first.Add(fileRefreshMaxWait); r.due.After(limit) {
		r.due = limit
	}
}

func (f *fileBrowser) changed(change fileChange, now time.Time) {
	if f.path != "" && change.affects(f.path) {
		f.pending.mark(now)
	}
	if f.loading {
		f.duringRead = append(f.duringRead, timedChange{change, now})
	}
}

type directoryRead struct {
	target, input string
	generation    int
	automatic     bool
}

func (f *fileBrowser) reset() {
	if f.cancel != nil {
		f.cancel()
	}
	*f = fileBrowser{generation: f.generation + 1}
}

func (f *fileBrowser) navigate(target string) *directoryRead {
	if f.cancel != nil {
		f.cancel()
		f.cancel = nil
	}
	f.err, f.refreshErr = "", ""
	return f.start(target, false)
}

func (f *fileBrowser) start(target string, automatic bool) *directoryRead {
	f.duringRead = nil
	f.generation++
	f.loading = true
	return &directoryRead{target: target, input: f.input, generation: f.generation, automatic: automatic}
}

func (f *fileBrowser) refresh() *directoryRead {
	if f.loading {
		f.err = ""
		return nil
	}
	f.pending = fileRefresh{}
	return f.navigate(f.path)
}

// Only the visible, active panel polls for work. Hidden tabs need no timer.
func (f *fileBrowser) visible(now time.Time) (*directoryRead, time.Duration) {
	if f.loading {
		return nil, 0
	}
	if f.path == "" && f.err == "" {
		return f.navigate(""), 0
	}
	if f.pending.due.IsZero() || f.refreshErr != "" {
		return nil, 0
	}
	if wait := f.pending.due.Sub(now); wait > 0 {
		return nil, wait
	}
	return f.start(f.path, true), 0
}

func (f *fileBrowser) finish(read *directoryRead, dir string, entries []os.FileInfo, err error) {
	if read.generation != f.generation || !f.loading {
		return
	}
	f.loading, f.cancel = false, nil
	changes := f.duringRead
	f.duringRead = nil
	if err != nil {
		if read.automatic {
			f.refreshErr = fmt.Sprintf("刷新 %s 失败：%v，请手动刷新", read.target, err)
		} else {
			f.err = fmt.Sprintf("无法打开 %s：%v", read.target, err)
			if f.input == read.input {
				f.input = f.path
			}
		}
		return
	}
	f.path, f.entries = dir, entries
	f.applySort()
	if !read.automatic && f.input == read.input {
		f.input = dir
	}
	f.pending = fileRefresh{}
	for _, change := range changes {
		f.changed(change.fileChange, change.at)
	}
}
