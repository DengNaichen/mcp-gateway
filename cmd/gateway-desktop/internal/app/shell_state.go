package app

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

type PlaygroundReplayIntent struct {
	Intent string

	RepoKey  string
	HasScope bool
}

// windowHost owns the attached mygo.Window reference, background polling
// cancellation, and window visibility flag.
type windowHost struct {
	mu        sync.Mutex
	win       *mygo.Window
	stopPoll  context.CancelFunc
	winHidden atomic.Bool
}

func (h *windowHost) attach(win *mygo.Window) context.Context {
	h.mu.Lock()
	if h.stopPoll != nil {
		h.stopPoll()
		h.stopPoll = nil
	}
	h.win = win
	pollCtx, cancel := context.WithCancel(context.Background())
	h.stopPoll = cancel
	h.mu.Unlock()
	return pollCtx
}

func (h *windowHost) detach() {
	h.mu.Lock()
	if h.stopPoll != nil {
		h.stopPoll()
		h.stopPoll = nil
	}
	h.win = nil
	h.mu.Unlock()
}

func (h *windowHost) current() *mygo.Window {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.win
}

func (h *windowHost) wake() {
	if win := h.current(); win != nil {
		win.Update(func() {})
	}
}

func (h *windowHost) SetHidden(hidden bool) {
	h.winHidden.Store(hidden)
}

func (h *windowHost) isHidden() bool {
	return h.winHidden.Load()
}

// toastQueue collects toast messages from any goroutine and drains them on the UI thread.
type toastQueue struct {
	mu      sync.Mutex
	Pending []string
}

func (q *toastQueue) Push(msg string) bool {
	msg = strings.TrimSpace(msg)
	if msg == "" {
		return false
	}
	q.mu.Lock()
	q.Pending = append(q.Pending, msg)
	q.mu.Unlock()
	return true
}

func (q *toastQueue) drain(c *ui.Context) {
	q.mu.Lock()
	if len(q.Pending) == 0 {
		q.mu.Unlock()
		return
	}
	msgs := q.Pending
	q.Pending = nil
	q.mu.Unlock()

	for _, msg := range msgs {
		c.Toast(msg)
	}
}

// headlessSync serializes UI state mutations and frame rendering when no
// native window is attached (e.g. headless ui.Tester under -race).
type headlessSync struct {
	viewMu  sync.Mutex
	queueMu sync.Mutex
	pending []func()
}

func (h *headlessSync) runOrQueue(fn func()) {
	if h.viewMu.TryLock() {
		h.drainLocked()
		fn()
		h.drainLocked()
		h.viewMu.Unlock()
		return
	}
	h.queueMu.Lock()
	h.pending = append(h.pending, fn)
	h.queueMu.Unlock()
}

func (h *headlessSync) enterFrame() func() {
	h.viewMu.Lock()
	h.drainLocked()
	return func() {
		h.drainLocked()
		h.viewMu.Unlock()
	}
}

func (h *headlessSync) drainLocked() {
	for {
		h.queueMu.Lock()
		if len(h.pending) == 0 {
			h.queueMu.Unlock()
			return
		}
		batch := h.pending
		h.pending = nil
		h.queueMu.Unlock()
		for _, fn := range batch {
			fn()
		}
	}
}

// navIntent holds cross-page navigation handoffs and the thread-safe active ViewID snapshot.
type navIntent struct {
	viewAtomic  atomic.Value // stores ViewID
	ServiceID   string
	serviceTool string
	quickSearch bool
	eventID     string
	approvalID  *string
	repoKey     string
	addService  bool
	replay      *PlaygroundReplayIntent
}

func (n *navIntent) currentView() ViewID {
	if v, ok := n.viewAtomic.Load().(ViewID); ok {
		return v
	}
	return ViewOverview
}

func (n *navIntent) setView(view ViewID) {
	n.viewAtomic.Store(view)
}

func (n *navIntent) openLogsApproval(approvalID string) {
	n.approvalID = &approvalID
	n.eventID = ""
	n.setView(ViewLogs)
}

func (n *navIntent) ConsumeApprovalID() (string, bool) {
	return takeIntent(&n.approvalID)
}

func takeValue[T any](slot *T) T {
	v := *slot
	var zero T
	*slot = zero
	return v
}

func takeIntent[T any](slot **T) (T, bool) {
	if *slot == nil {
		var zero T
		return zero, false
	}
	val := **slot
	*slot = nil
	return val, true
}

// sessionState tracks bootstrap loading, refresh, and async busy count.
// Embedded in DesktopUI so existing callers and tests keep direct field access.
type sessionState struct {
	Loading    bool
	BootError  string
	Refreshing bool
	BusyCount  int
}

func (s *sessionState) beginBusy() {
	s.BusyCount++
}

func (s *sessionState) endBusy() {
	if s.BusyCount > 0 {
		s.BusyCount--
	}
}

func (s *sessionState) beginRefresh(hasState bool) {
	s.Refreshing = true
	if !hasState {
		s.Loading = true
	}
}

func (s *sessionState) finishRefresh() {
	s.Refreshing = false
	s.Loading = false
}

func (s *sessionState) markReady() {
	s.BootError = ""
	s.Loading = false
}
