package desktop

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"time"

	"sshub/internal/transfer"
)

func (a *app) upload(tab *sessionTab, dir string, files []string) {
	batch := &transferBatch{}
	for _, file := range files {
		a.enqueue(tab, transfer.Request{Upload: true, Source: file, Destination: path.Join(dir, filepath.Base(file))}, batch)
	}
}

func (a *app) runTransfer(ctx context.Context, task *transferTask, done chan struct{}) {
	request := task.request
	var started, topLevelConflict bool
	request.Conflict = func(ctx context.Context, target string) (transfer.Decision, error) {
		// A conflict on the top-level file happens before any remote write.
		// Skipping a child, however, says nothing about earlier siblings.
		topLevelConflict = topLevelConflict || target == request.Destination
		if task.batch != nil && task.batch.policy != 0 {
			return transfer.Decision{Choice: task.batch.policy}, nil
		}
		p := &fileConflict{task: task, server: task.server, path: target, reply: make(chan transfer.Decision, 1)}
		a.dispatch(func() { a.queue.showConflict(p) })
		select {
		case d := <-p.reply:
			return d, nil
		case <-ctx.Done():
			return transfer.Decision{}, ctx.Err()
		}
	}
	last := time.Time{}
	published := 0
	request.Progress = func(p transfer.Progress) {
		if time.Since(last) < 150*time.Millisecond {
			return
		}
		last = time.Now()
		refresh := request.Upload && p.Files > published && p.Destination != request.Destination
		published = p.Files
		a.dispatch(func() {
			if a.queue.updateProgress(task, p) && refresh {
				a.transferChangedFiles(task)
			}
		})
	}
	var progress transfer.Progress
	err := ctx.Err()
	if err == nil {
		files, openErr := task.transport.client.OpenFiles(ctx)
		err = openErr
		if err == nil {
			started = true
			progress, err = transfer.Run(ctx, files.Client, request)
			files.Close()
		}
	}
	// Shutdown may discard UI callbacks. Release worker resources first.
	task.transport.release()
	task.cancel()
	close(done)
	a.dispatch(func() {
		if started && (!topLevelConflict || progress.Destination != "") {
			a.transferChangedFiles(task)
		}
		a.queue.finish(task, progress, err)
		a.scheduleTransfer()
	})
}

func (a *app) transferChangedFiles(task *transferTask) {
	if !task.request.Upload {
		return
	}
	if tab := a.tabByID(task.tabID); tab != nil {
		tab.filesChanged(task.transport, fileChange{target: task.request.Destination, tree: true}, time.Now())
	}
}

func bytesText(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d B", n)
	}
	if n < 1024*1024 {
		return fmt.Sprintf("%.1f KiB", float64(n)/1024)
	}
	return fmt.Sprintf("%.1f MiB", float64(n)/(1024*1024))
}
