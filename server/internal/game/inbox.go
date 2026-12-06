package game

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	defaultMaxSessionInboxSize = 16
	defaultInboxWarnInterval   = time.Second
)

type inboxItemKind uint8

const (
	inboxKindConnect inboxItemKind = iota + 1
	inboxKindDisconnect
	inboxKindGameplay
)

type enqueueResult uint8

const (
	enqueueOK enqueueResult = iota
	enqueueClosed
	enqueueFullSession
	enqueueFullGlobal
)

type inboxItem struct {
	kind          inboxItemKind
	name          string
	sessionID     uuid.UUID
	correlationID string
	run           func()
}

type enqueueOutcome struct {
	result           enqueueResult
	gameplayQueued   int
	gameplayCapacity int
	sessionQueued    int
	sessionCapacity  int
	droppedTotal     uint64
	shouldWarn       bool
	suppressed       uint64
}

// gameInbox provides an atomic FIFO queue separating unbounded server lifecycle
// events from per-session and global bounded gameplay requests.
type gameInbox struct {
	mu             sync.Mutex
	closed         bool
	maxGameplay    int
	maxPerSession  int
	warnInterval   time.Duration
	now            func() time.Time
	gameplayCount  int
	bySession      map[uuid.UUID]int
	items          []inboxItem
	spare          []inboxItem
	droppedTotal   uint64
	lastWarnAt     time.Time
	warnSuppressed uint64
}

func newGameInbox(maxGameplay, maxPerSession int) *gameInbox {
	if maxGameplay <= 0 {
		maxGameplay = defaultInboxBufferSize
	}
	if maxPerSession <= 0 {
		maxPerSession = defaultMaxSessionInboxSize
	}
	if maxPerSession > maxGameplay {
		maxPerSession = maxGameplay
	}
	return &gameInbox{
		maxGameplay:   maxGameplay,
		maxPerSession: maxPerSession,
		warnInterval:  defaultInboxWarnInterval,
		now:           time.Now,
		bySession:     make(map[uuid.UUID]int),
		items:         make([]inboxItem, 0, maxGameplay),
		spare:         make([]inboxItem, 0, maxGameplay),
	}
}

func (q *gameInbox) enqueue(item inboxItem) enqueueOutcome {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		return enqueueOutcome{result: enqueueClosed}
	}

	if item.kind == inboxKindGameplay {
		if q.maxPerSession > 0 && q.bySession[item.sessionID] >= q.maxPerSession {
			return q.recordDropLocked(enqueueFullSession, item.sessionID)
		}
		if q.gameplayCount >= q.maxGameplay {
			return q.recordDropLocked(enqueueFullGlobal, item.sessionID)
		}
		q.gameplayCount++
		q.bySession[item.sessionID]++
	}

	q.items = append(q.items, item)
	return enqueueOutcome{
		result:           enqueueOK,
		gameplayQueued:   q.gameplayCount,
		gameplayCapacity: q.maxGameplay,
		sessionQueued:    q.bySession[item.sessionID],
		sessionCapacity:  q.maxPerSession,
		droppedTotal:     q.droppedTotal,
	}
}

func (q *gameInbox) recordDropLocked(res enqueueResult, sessionID uuid.UUID) enqueueOutcome {
	q.droppedTotal++

	var shouldWarn bool
	var suppressed uint64
	now := q.now()
	if q.lastWarnAt.IsZero() || now.Sub(q.lastWarnAt) >= q.warnInterval {
		shouldWarn = true
		suppressed = q.warnSuppressed
		q.warnSuppressed = 0
		q.lastWarnAt = now
	} else {
		q.warnSuppressed++
	}

	return enqueueOutcome{
		result:           res,
		gameplayQueued:   q.gameplayCount,
		gameplayCapacity: q.maxGameplay,
		sessionQueued:    q.bySession[sessionID],
		sessionCapacity:  q.maxPerSession,
		droppedTotal:     q.droppedTotal,
		shouldWarn:       shouldWarn,
		suppressed:       suppressed,
	}
}

func (q *gameInbox) takeBatch() []inboxItem {
	q.mu.Lock()
	if len(q.items) == 0 {
		q.mu.Unlock()
		return nil
	}
	batch := q.items
	q.items = q.spare[:0]
	q.spare = nil
	q.gameplayCount = 0
	clear(q.bySession)
	q.mu.Unlock()
	return batch
}

func (q *gameInbox) releaseBatch(batch []inboxItem) {
	if batch == nil {
		return
	}
	clear(batch)

	q.mu.Lock()
	if !q.closed && q.spare == nil && cap(batch) <= q.maxGameplay*4 {
		q.spare = batch[:0]
	}
	q.mu.Unlock()
}

func (q *gameInbox) closeAndDrain() []inboxItem {
	q.mu.Lock()
	q.closed = true
	pending := q.items
	q.items = nil
	q.spare = nil
	q.gameplayCount = 0
	clear(q.bySession)
	q.mu.Unlock()
	return pending
}
