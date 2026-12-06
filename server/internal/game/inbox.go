package game

import (
	"sync"
	"time"

	"github.com/google/uuid"
)

const (
	defaultMaxSessionInboxSize = 16
	defaultLifecycleInboxSize  = 1024
	defaultInboxWarnInterval   = time.Second
)

type inboxItemKind uint8

const (
	// Zero value marks a compacted/coalesced tombstone entry.
	inboxKindConnect inboxItemKind = iota + 1
	inboxKindDisconnect
	inboxKindGameplay
)

type enqueueResult uint8

const (
	enqueueOK enqueueResult = iota
	enqueueClosed
	enqueueFaulted
	enqueueStopping
	enqueueFullSession
	enqueueFullGlobal
	enqueueFullLifecycle
)

type inboxItem struct {
	kind          inboxItemKind
	name          string
	sessionID     uuid.UUID
	correlationID string
	run           func()
}

type inboxStats struct {
	rejectedClosed              uint64
	rejectedFaulted             uint64
	rejectedStopping            uint64
	rejectedGameplaySession     uint64
	rejectedGameplayGlobal      uint64
	rejectedConnectLifecycle    uint64
	rejectedDisconnectLifecycle uint64
	coalescedLifecycle          uint64
	deduplicatedDisconnects     uint64
}

type enqueueOutcome struct {
	result            enqueueResult
	gameplayQueued    int
	gameplayCapacity  int
	sessionQueued     int
	sessionCapacity   int
	lifecycleQueued   int
	lifecycleCapacity int
	droppedTotal      uint64
	shouldWarn        bool
	suppressed        uint64
	deduplicated      bool
	coalesced         bool
}

// gameInbox provides an atomic, bounded FIFO queue shared by lifecycle and gameplay events.
//
// Accounting invariant: gameplayCount and bySession track queued gameplay items waiting in
// items for the next tick (reset at takeBatch(), not including the currently executing batch),
// so total uncompleted gameplay work across executing and queued batches is <= 2*maxGameplay.
// Lifecycle events have an independent bound (maxLifecycle, with connects capped at maxConnects)
// so gameplay saturation never rejects connects/disconnects while memory stays strictly bounded.
type gameInbox struct {
	mu                 sync.Mutex
	closed             bool
	faulted            bool
	stopping           bool
	emergencyStopping  bool
	maxGameplay        int
	maxPerSession      int
	maxLifecycle       int
	maxConnects        int
	warnInterval       time.Duration
	now                func() time.Time
	gameplayCount      int
	connectCount       int
	disconnectCount    int
	tombstones         int
	bySession          map[uuid.UUID]int
	pendingConnects    map[uuid.UUID]int
	pendingDisconnects map[uuid.UUID]struct{}
	items              []inboxItem
	spare              []inboxItem
	droppedTotal       uint64
	lastWarnAt         time.Time
	warnSuppressed     uint64
	stats              inboxStats
}

func newGameInbox(maxGameplay, maxPerSession, maxLifecycle int) *gameInbox {
	if maxGameplay <= 0 {
		maxGameplay = defaultInboxBufferSize
	}
	if maxPerSession <= 0 {
		maxPerSession = defaultMaxSessionInboxSize
	}
	if maxPerSession > maxGameplay {
		maxPerSession = maxGameplay
	}
	if maxLifecycle <= 0 {
		maxLifecycle = defaultLifecycleInboxSize
	}
	maxConnects := maxLifecycle / 2
	if maxConnects < 1 {
		maxConnects = 1
	}

	return &gameInbox{
		maxGameplay:        maxGameplay,
		maxPerSession:      maxPerSession,
		maxLifecycle:       maxLifecycle,
		maxConnects:        maxConnects,
		warnInterval:       defaultInboxWarnInterval,
		now:                time.Now,
		bySession:          make(map[uuid.UUID]int),
		pendingConnects:    make(map[uuid.UUID]int),
		pendingDisconnects: make(map[uuid.UUID]struct{}),
		items:              make([]inboxItem, 0, maxGameplay),
		spare:              make([]inboxItem, 0, maxGameplay),
	}
}

func (q *gameInbox) enterFaulted() {
	q.mu.Lock()
	q.faulted = true
	q.purgeNonDisconnectLocked()
	q.mu.Unlock()
}

func (q *gameInbox) enterStopping(emergency bool) {
	q.mu.Lock()
	q.stopping = true
	if emergency {
		q.emergencyStopping = true
	} else if !q.emergencyStopping {
		q.purgeNonDisconnectLocked()
	}
	q.mu.Unlock()
}

func (q *gameInbox) purgeNonDisconnectLocked() {
	write := 0
	for _, item := range q.items {
		if item.kind != inboxKindDisconnect {
			continue
		}
		q.items[write] = item
		write++
	}
	clear(q.items[write:])
	q.items = q.items[:write]
	q.gameplayCount = 0
	q.connectCount = 0
	q.tombstones = 0
	clear(q.bySession)
	clear(q.pendingConnects)
}

func (q *gameInbox) enqueue(item inboxItem) enqueueOutcome {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.closed {
		q.stats.rejectedClosed++
		return enqueueOutcome{result: enqueueClosed}
	}
	if q.emergencyStopping {
		q.stats.rejectedStopping++
		return enqueueOutcome{result: enqueueStopping}
	}

	switch item.kind {
	case inboxKindGameplay:
		if q.stopping {
			q.stats.rejectedStopping++
			return q.recordDropLocked(enqueueStopping, item.sessionID)
		}
		if q.faulted {
			q.stats.rejectedFaulted++
			return q.recordDropLocked(enqueueFaulted, item.sessionID)
		}
		if q.maxPerSession > 0 && q.bySession[item.sessionID] >= q.maxPerSession {
			q.stats.rejectedGameplaySession++
			return q.recordDropLocked(enqueueFullSession, item.sessionID)
		}
		if q.gameplayCount >= q.maxGameplay {
			q.stats.rejectedGameplayGlobal++
			return q.recordDropLocked(enqueueFullGlobal, item.sessionID)
		}
		if len(q.items) >= q.maxGameplay+q.maxLifecycle && q.tombstones > 0 {
			q.compactLocked()
		}
		q.gameplayCount++
		q.bySession[item.sessionID]++
		q.items = append(q.items, item)

	case inboxKindConnect:
		if q.stopping {
			q.stats.rejectedStopping++
			return q.recordDropLocked(enqueueStopping, item.sessionID)
		}
		if q.faulted {
			q.stats.rejectedFaulted++
			return q.recordDropLocked(enqueueFaulted, item.sessionID)
		}
		if _, dup := q.pendingConnects[item.sessionID]; dup {
			return q.okOutcomeLocked(item.sessionID, true, false)
		}
		if q.connectCount >= q.maxConnects || q.connectCount+q.disconnectCount >= q.maxLifecycle {
			q.stats.rejectedConnectLifecycle++
			return q.recordDropLocked(enqueueFullLifecycle, item.sessionID)
		}
		if len(q.items) >= q.maxGameplay+q.maxLifecycle && q.tombstones > 0 {
			q.compactLocked()
		}
		idx := len(q.items)
		q.items = append(q.items, item)
		q.pendingConnects[item.sessionID] = idx
		q.connectCount++

	case inboxKindDisconnect:
		if _, exists := q.pendingDisconnects[item.sessionID]; exists {
			q.stats.deduplicatedDisconnects++
			return q.okOutcomeLocked(item.sessionID, true, false)
		}
		// Coalesce an unconsumed connect+disconnect pair for the same session ID within one tick.
		if idx, exists := q.pendingConnects[item.sessionID]; exists {
			q.items[idx] = inboxItem{}
			delete(q.pendingConnects, item.sessionID)
			q.connectCount--
			q.tombstones++
			q.stats.coalescedLifecycle++
			if q.tombstones >= q.maxLifecycle || len(q.items) >= q.maxGameplay+q.maxLifecycle {
				q.compactLocked()
			}
			return q.okOutcomeLocked(item.sessionID, false, true)
		}
		if q.connectCount+q.disconnectCount >= q.maxLifecycle {
			q.stats.rejectedDisconnectLifecycle++
			return q.recordDropLocked(enqueueFullLifecycle, item.sessionID)
		}
		if len(q.items) >= q.maxGameplay+q.maxLifecycle && q.tombstones > 0 {
			q.compactLocked()
		}
		q.items = append(q.items, item)
		q.pendingDisconnects[item.sessionID] = struct{}{}
		q.disconnectCount++
	}

	return q.okOutcomeLocked(item.sessionID, false, false)
}

func (q *gameInbox) okOutcomeLocked(sessionID uuid.UUID, deduplicated, coalesced bool) enqueueOutcome {
	return enqueueOutcome{
		result:            enqueueOK,
		gameplayQueued:    q.gameplayCount,
		gameplayCapacity:  q.maxGameplay,
		sessionQueued:     q.bySession[sessionID],
		sessionCapacity:   q.maxPerSession,
		lifecycleQueued:   q.connectCount + q.disconnectCount,
		lifecycleCapacity: q.maxLifecycle,
		droppedTotal:      q.droppedTotal,
		deduplicated:      deduplicated,
		coalesced:         coalesced,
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
		result:            res,
		gameplayQueued:    q.gameplayCount,
		gameplayCapacity:  q.maxGameplay,
		sessionQueued:     q.bySession[sessionID],
		sessionCapacity:   q.maxPerSession,
		lifecycleQueued:   q.connectCount + q.disconnectCount,
		lifecycleCapacity: q.maxLifecycle,
		droppedTotal:      q.droppedTotal,
		shouldWarn:        shouldWarn,
		suppressed:        suppressed,
	}
}

func (q *gameInbox) compactLocked() {
	if q.tombstones == 0 {
		return
	}
	write := 0
	for _, item := range q.items {
		if item.kind == 0 {
			continue
		}
		q.items[write] = item
		if item.kind == inboxKindConnect {
			q.pendingConnects[item.sessionID] = write
		}
		write++
	}
	clear(q.items[write:])
	q.items = q.items[:write]
	q.tombstones = 0
}

func (q *gameInbox) resetCountersLocked() {
	q.gameplayCount = 0
	q.connectCount = 0
	q.disconnectCount = 0
	q.tombstones = 0
	clear(q.bySession)
	clear(q.pendingConnects)
	clear(q.pendingDisconnects)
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
	q.resetCountersLocked()
	q.mu.Unlock()
	return batch
}

func (q *gameInbox) releaseBatch(batch []inboxItem) {
	if batch == nil {
		return
	}
	clear(batch)

	q.mu.Lock()
	if !q.closed && q.spare == nil && cap(batch) <= (q.maxGameplay+q.maxLifecycle)*2 {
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
	q.resetCountersLocked()
	q.mu.Unlock()
	return pending
}

func (q *gameInbox) snapshotStats() inboxStats {
	q.mu.Lock()
	s := q.stats
	q.mu.Unlock()
	return s
}

func (q *gameInbox) queuedCounts() (gameplay, lifecycle int) {
	q.mu.Lock()
	gameplay = q.gameplayCount
	lifecycle = q.connectCount + q.disconnectCount
	q.mu.Unlock()
	return gameplay, lifecycle
}
