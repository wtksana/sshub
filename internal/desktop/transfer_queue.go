package desktop

import (
	"context"
	"errors"
	"slices"
	"time"

	"sshub/internal/library"
	"sshub/internal/transfer"
)

type transferState uint8

const (
	transferWaiting transferState = iota
	transferRunning
	transferConflicted
	transferCanceling
	transferCompleted
	transferFailed
	transferCanceled
)

func (s transferState) canCancel() bool {
	return s == transferWaiting || s == transferRunning || s == transferConflicted
}

type transferTask struct {
	id, tabID, retryOf int
	server             string
	profile            library.Profile
	jump               *library.Profile
	request            transfer.Request
	batch              *transferBatch
	pending            *pendingConnection
	transport          *sharedTransport
	state              transferState
	err                string
	progress           transfer.Progress
	started            time.Time
	cancel             context.CancelFunc
}

type transferBatch struct{ policy transfer.Choice }

const (
	transferWaitingLimit = 256
	transferHistoryLimit = 256
)

// Only the UI thread moves tasks between these collections. A waiting task
// owns either a place on a handshake or one retained transport reference.
type transferQueue struct {
	nextID   int
	waiting  []*transferTask
	current  *transferTask
	done     chan struct{}
	history  []*transferTask
	conflict *fileConflict
}

func (q *transferQueue) active() []*transferTask {
	if q.current == nil {
		return slices.Clone(q.waiting)
	}
	return append([]*transferTask{q.current}, q.waiting...)
}

func (q *transferQueue) clearHistory() { q.history = nil }

func (q *transferQueue) canCancel() bool {
	return len(q.waiting) > 0 || q.current != nil && q.current.state.canCancel()
}

func (a *app) hasTransfers() bool {
	return a.queue.current != nil || len(a.queue.waiting) > 0
}

func (a *app) hasTabTransfers(id int) bool {
	q := &a.queue
	return q.current != nil && q.current.tabID == id || slices.ContainsFunc(q.waiting, func(t *transferTask) bool { return t.tabID == id })
}

func (q *transferQueue) canRetry(t *transferTask) bool {
	if t.state != transferFailed && t.state != transferCanceled {
		return false
	}
	return slices.Contains(q.history, t) && (q.current == nil || q.current.retryOf != t.id) &&
		!slices.ContainsFunc(q.waiting, func(w *transferTask) bool { return w.retryOf == t.id })
}

func (a *app) queueFull() bool {
	if len(a.queue.waiting) < transferWaitingLimit {
		return false
	}
	a.actionError = "传输队列已满，请等待部分任务完成"
	return true
}

func (a *app) enqueue(tab *sessionTab, request transfer.Request, batch *transferBatch) {
	if a.queueFull() {
		return
	}
	if tab == nil || tab.transport == nil || !tab.transport.retain() {
		a.actionError = "请先连接该服务器"
		return
	}
	var jump *library.Profile
	if tab.jump != nil {
		jump = new(*tab.jump)
	}
	a.queue.add(&transferTask{
		tabID: tab.key, server: tab.profile.Name, profile: tab.profile, jump: jump,
		transport: tab.transport, request: request, batch: batch,
	})
	a.scheduleTransfer()
}

func sameJump(x, y *library.Profile) bool { return x == y || x != nil && y != nil && *x == *y }

func (a *app) retryTransfer(original *transferTask) {
	if !a.queue.canRetry(original) || a.queueFull() {
		return
	}
	tab := a.tabByID(original.tabID)
	if tab == nil || tab.profile != original.profile || !sameJump(tab.jump, original.jump) {
		tab = &sessionTab{profile: original.profile, jump: original.jump, status: "待连接"}
		if !a.addTab(tab) {
			return
		}
	}
	task := &transferTask{
		tabID: tab.key, server: original.server, profile: original.profile, jump: original.jump,
		request: original.request, batch: &transferBatch{}, retryOf: original.id,
	}
	if tab.transport == nil && tab.pending == nil {
		a.startConnection(tab, true)
	}
	task.pending = tab.pending
	a.queue.add(task)
	if task.pending != nil {
		return
	}
	if tab.transport == nil || !tab.transport.retain() {
		a.queue.finish(task, transfer.Progress{}, connectionError(tab.err))
		return
	}
	task.transport = tab.transport
	a.scheduleTransfer()
}

func connectionError(reason string) error {
	if reason == "" {
		reason = "连接已断开"
	}
	return errors.New(reason)
}

func (q *transferQueue) add(t *transferTask) {
	q.nextID++
	t.id, t.state = q.nextID, transferWaiting
	q.waiting = append(q.waiting, t)
}

func (q *transferQueue) startNext(parent context.Context) (context.Context, *transferTask) {
	if q.current != nil {
		return nil, nil
	}
	for i, t := range q.waiting {
		if t.transport == nil {
			continue
		}
		q.waiting = slices.Delete(q.waiting, i, i+1)
		q.current, q.done = t, make(chan struct{})
		ctx, cancel := context.WithCancel(parent)
		t.state, t.started, t.cancel = transferRunning, time.Now(), cancel
		return ctx, t
	}
	return nil, nil
}

func (a *app) scheduleTransfer() {
	if a.closing.Load() {
		return
	}
	if ctx, t := a.queue.startNext(a.workCtx); t != nil {
		go a.runTransfer(ctx, t, a.queue.done)
	}
}

func (q *transferQueue) finish(t *transferTask, progress transfer.Progress, err error) {
	if q.current == t {
		q.current, q.done, q.conflict = nil, nil, nil
	} else {
		i := slices.Index(q.waiting, t)
		if i < 0 {
			return
		}
		q.waiting = slices.Delete(q.waiting, i, i+1)
	}
	t.state, t.progress = transferCompleted, progress
	t.pending, t.cancel, t.transport = nil, nil, nil
	if err != nil {
		t.state, t.err = transferFailed, err.Error()
		if errors.Is(err, context.Canceled) {
			t.state = transferCanceled
			if err == context.Canceled {
				t.err = ""
			}
		}
	}
	q.history = slices.Insert(q.history, 0, t)
	if len(q.history) > transferHistoryLimit {
		q.history = slices.Delete(q.history, transferHistoryLimit, len(q.history))
	}
}

func (q *transferQueue) dependsOn(p *pendingConnection) bool {
	return p != nil && slices.ContainsFunc(q.waiting, func(t *transferTask) bool { return t.pending == p })
}

func (a *app) resolveTransfers(p *pendingConnection, transport *sharedTransport, err error) {
	if p == nil {
		return
	}
	for _, t := range slices.Clone(a.queue.waiting) {
		if t.pending != p {
			continue
		}
		if err != nil {
			a.queue.finish(t, transfer.Progress{}, err)
		} else if transport == nil || !transport.retain() {
			a.queue.finish(t, transfer.Progress{}, connectionError(""))
		} else {
			t.pending, t.transport = nil, transport
		}
	}
	a.scheduleTransfer()
}

func (a *app) cancelTransfers(tabID int) {
	for _, t := range a.queue.active() {
		if tabID == 0 || t.tabID == tabID {
			a.cancelTransfer(t)
		}
	}
}

func (a *app) cancelTransfer(t *transferTask) {
	if !t.state.canCancel() {
		return
	}
	q := &a.queue
	if t == q.current {
		t.state, q.conflict = transferCanceling, nil
		t.cancel()
		return
	}
	p := t.pending
	if t.transport != nil {
		t.transport.release()
	}
	q.finish(t, transfer.Progress{}, context.Canceled)
	if p != nil && (p.retryOnly || p.detached.Load()) && !q.dependsOn(p) {
		a.disconnect(p.tab)
	}
}

func (q *transferQueue) updateProgress(t *transferTask, p transfer.Progress) bool {
	if q.current != t || t.state != transferRunning {
		return false
	}
	t.progress = p
	return true
}

func (q *transferQueue) showConflict(p *fileConflict) {
	if q.current == p.task && p.task.state == transferRunning {
		q.conflict, p.task.state = p, transferConflicted
	}
}

func (q *transferQueue) answerConflict(p *fileConflict, choice transfer.Choice) {
	if q.conflict != p || p.task.state != transferConflicted {
		return
	}
	q.conflict, p.task.state = nil, transferRunning
	// The worker waits for this reply before reading batch policy again.
	if p.applyAll && (choice == transfer.Overwrite || choice == transfer.Skip) && p.task.batch != nil {
		p.task.batch.policy = choice
	}
	p.reply <- transfer.Decision{Choice: choice, Name: p.name, ApplyAll: p.applyAll}
}
