package desktop

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"sshub/internal/connection"
	"sshub/internal/library"
	"sshub/internal/transfer"
	layout "sshub/internal/workspace"
)

func TestTransferHistoryBoundPreservesActiveAndRecentTasks(t *testing.T) {
	q := &transferQueue{}
	early := &transferTask{}
	q.add(early)
	waiting := &transferTask{}
	q.add(waiting)
	for range 1000 {
		task := &transferTask{}
		q.add(task)
		q.finish(task, transfer.Progress{}, context.Canceled)
	}
	q.finish(early, transfer.Progress{}, errors.New("late failure"))
	if len(q.history) != transferHistoryLimit || q.history[0] != early || q.history[transferHistoryLimit-1].id != q.nextID-transferHistoryLimit+2 || len(q.waiting) != 1 || q.waiting[0] != waiting {
		t.Fatal("queue lost pending or recently finished tasks")
	}
	q.clearHistory()
	if !q.canCancel() || q.canRetry(early) || len(q.waiting) != 1 {
		t.Fatal("clear affected active queue or stale retry")
	}
}

func TestTransferQueueCapacityAndReadyOrder(t *testing.T) {
	a := &app{}
	q := &a.queue
	tab := &sessionTab{key: 2, transport: newTransport(&connection.Client{})}
	defer tab.transport.release()
	pending := &pendingConnection{tab: tab}
	first := &transferTask{pending: pending}
	q.add(first)
	for range 2 {
		tab.transport.retain()
		q.add(&transferTask{transport: tab.transport, tabID: tab.key})
	}
	ctx, running := q.startNext(t.Context())
	if running.id != 2 || running.state != transferRunning {
		t.Fatal("blocked on pending connection")
	}
	for range transferWaitingLimit - 2 {
		a.enqueue(tab, transfer.Request{}, nil)
	}
	a.enqueue(tab, transfer.Request{}, nil)
	if len(q.waiting) != transferWaitingLimit || !strings.Contains(a.actionError, "已满") || tab.transport.refs != transferWaitingLimit+1 {
		t.Fatal("incorrect capacity or reference count", tab.transport.refs)
	}
	original := &transferTask{id: 999, state: transferFailed}
	q.history = []*transferTask{original}
	a.retryTransfer(original)
	if len(a.tabs) != 0 {
		t.Fatal("queue overflow created a tab")
	}
	a.cancelTransfer(q.waiting[1])
	if tab.transport.refs != transferWaitingLimit || len(q.waiting) != transferWaitingLimit-1 {
		t.Fatal("waiting cancellation did not return slot and reference")
	}
	a.enqueue(tab, transfer.Request{}, nil)
	a.resolveTransfers(pending, tab.transport, nil)
	a.cancelTransfer(running)
	if _, next := q.startNext(t.Context()); next != nil || ctx.Err() == nil {
		t.Fatal("started before worker finished")
	}
	running.transport.release()
	q.finish(running, transfer.Progress{}, ctx.Err())
	_, next := q.startNext(t.Context())
	if next != first {
		t.Fatal("original order lost after handshake")
	}
	a.cancelTransfers(0)
	next.transport.release()
	q.finish(next, transfer.Progress{}, context.Canceled)
	if tab.transport.refs != 1 || a.hasTransfers() {
		t.Fatal("bulk cleanup leaked references")
	}
}

func TestTransferConflictCancellationAndFinalResult(t *testing.T) {
	for _, tc := range []struct {
		name string
		err  error
		want transferState
	}{
		{"published", nil, transferCompleted},
		{"failure", errors.New("disk full"), transferFailed},
		{"cleanup", fmt.Errorf("%w: .partial", context.Canceled), transferCanceled},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a := &app{}
			q := &a.queue
			calls := 0
			task := &transferTask{id: 1, tabID: 3, batch: &transferBatch{}, state: transferRunning, cancel: func() { calls++ }}
			q.current = task
			p := &fileConflict{task: task, applyAll: true, reply: make(chan transfer.Decision, 1)}
			q.showConflict(p)
			if task.state != transferConflicted || !task.state.canCancel() {
				t.Fatal("conflict state")
			}
			a.cancelConflict(p)
			a.cancelTransfer(task)
			q.showConflict(p)
			if q.updateProgress(task, transfer.Progress{Bytes: 42}) || task.progress.Bytes != 0 {
				t.Fatal("accepted late progress")
			}
			for _, choice := range []transfer.Choice{transfer.Overwrite, transfer.SaveAs, transfer.Skip} {
				q.answerConflict(p, choice)
			}
			q.clearHistory()
			if q.conflict != nil || task.batch.policy != 0 || len(p.reply) != 0 || calls != 1 || task.state != transferCanceling || q.canRetry(task) || q.canCancel() || !a.hasTabTransfers(3) || !a.hasTransfers() {
				t.Fatal("canceling task changed by late event")
			}
			progress := transfer.Progress{Files: 1, Bytes: 1024}
			q.finish(task, progress, tc.err)
			if task.state != tc.want || task.progress != progress || a.hasTransfers() || q.canRetry(task) != (tc.err != nil) || tc.err != nil && task.err != tc.err.Error() {
				t.Fatalf("incorrect final result: %+v", task)
			}
		})
	}
}

func TestTransferAcceptedConflictSurvivesCancel(t *testing.T) {
	a := &app{}
	task := &transferTask{state: transferRunning, batch: &transferBatch{}, cancel: func() {}}
	a.queue.current = task
	p := &fileConflict{task: task, applyAll: true, reply: make(chan transfer.Decision, 1)}
	a.queue.showConflict(p)
	a.queue.answerConflict(p, transfer.Skip)
	a.cancelConflict(p)
	if task.state != transferRunning {
		t.Fatal("stale cancel")
	}
	a.cancelTransfer(task)
	if task.batch.policy != transfer.Skip || (<-p.reply).Choice != transfer.Skip {
		t.Fatal("accepted policy lost")
	}
}

func pendingRetries(t *testing.T, retryOnly bool) (*app, *pendingConnection, context.Context) {
	t.Helper()
	a := &app{workCtx: t.Context(), layout: layout.New()}
	tab := &sessionTab{profile: library.Profile{ID: "origin", Name: "host"}, jump: &library.Profile{ID: "jump"}, status: "连接中"}
	if !a.addTab(tab) {
		t.Fatal(a.actionError)
	}
	ctx, cancel := context.WithCancel(t.Context())
	t.Cleanup(cancel)
	p := &pendingConnection{tab: tab, retryOnly: retryOnly}
	tab.pending, tab.cancel = p, cancel
	for _, path := range []string{"/one", "/two"} {
		original := &transferTask{
			profile: tab.profile, jump: tab.jump, tabID: tab.key, server: tab.profile.Name,
			request: transfer.Request{Upload: true, Source: "file", Destination: path},
			batch:   &transferBatch{policy: transfer.Skip},
		}
		a.queue.add(original)
		a.queue.finish(original, transfer.Progress{Bytes: 99}, errors.New("failed"))
		a.retryTransfer(original)
		a.retryTransfer(original)
		task := a.queue.waiting[len(a.queue.waiting)-1]
		if task.pending != p || task.state != transferWaiting || task.batch.policy != 0 || task.progress.Bytes != 0 ||
			task.request.Destination != path || task.profile != original.profile || task.jump.ID != "jump" ||
			task.id == original.id || a.queue.canRetry(original) {
			t.Fatal("retry lost snapshot or shared progress")
		}
	}
	if len(a.queue.waiting) != 2 {
		t.Fatal("duplicate retries")
	}
	return a, p, ctx
}

func TestTransferPendingOwnership(t *testing.T) {
	for _, tc := range []struct {
		name                    string
		retryOnly, detach, stop bool
	}{
		{"terminal", false, false, false}, {"retry", true, false, true}, {"closed terminal", false, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			a, p, ctx := pendingRetries(t, tc.retryOnly)
			if tc.detach {
				p.detached.Store(true)
				a.removeTab(p.tab.key)
			}
			first := a.queue.waiting[0]
			a.cancelTransfer(first)
			if first.state != transferCanceled || ctx.Err() != nil || !a.queue.canRetry(a.queue.history[2]) {
				t.Fatal("canceled shared handshake or lost retry")
			}
			a.cancelTransfers(0)
			if (ctx.Err() != nil) != tc.stop || a.hasTransfers() {
				t.Fatal("wrong handshake owner")
			}
		})
	}
}

func TestTransferPendingFailureDoesNotFollowReconnect(t *testing.T) {
	for _, err := range []error{fmt.Errorf("auth: %w", context.Canceled), errors.New("connection refused"), connectionError("连接后立即断开")} {
		a, p, _ := pendingRetries(t, true)
		a.resolveTransfers(p, nil, err)
		if a.hasTransfers() || len(a.queue.history) != 4 {
			t.Fatal("stranded pending retry")
		}
		for _, task := range a.queue.history[:2] {
			if task.pending != nil || !a.queue.canRetry(task) || (task.state == transferCanceled) != errors.Is(err, context.Canceled) || task.err != err.Error() {
				t.Fatal("lost handshake result")
			}
		}
		transport := newTransport(&connection.Client{})
		a.resolveTransfers(&pendingConnection{tab: p.tab}, transport, nil)
		if transport.refs != 1 || a.hasTransfers() {
			t.Fatal("retry migrated to another handshake")
		}
		transport.release()
	}
}

func TestTransferHandoffReferences(t *testing.T) {
	a, p, _ := pendingRetries(t, true)
	p.detached.Store(true)
	a.removeTab(p.tab.key)
	a.queue.current = &transferTask{state: transferCanceling}
	transport := newTransport(&connection.Client{})
	a.handoffTransfers(p, transport)
	if len(a.tabs) != 0 || transport.refs != 2 || p.tab.transport != nil || p.tab.pending != nil {
		t.Fatal("handoff retained terminal ownership")
	}
	a.cancelTransfers(p.tab.key)
	if transport.retain() {
		t.Fatal("final waiting owner did not release")
	}
}
