package game

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestInboxFIFOLifecyclePreservedUnderSaturation(t *testing.T) {
	q := newGameInbox(2, 2, 16)
	s0 := uuid.New()
	s1 := uuid.New()
	s2 := uuid.New()

	var order []string
	if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: s1, run: func() { order = append(order, "connect-1") }}); out.result != enqueueOK {
		t.Fatalf("expected connect-1 enqueueOK, got %v", out.result)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1, run: func() { order = append(order, "gp-1") }}); out.result != enqueueOK {
		t.Fatalf("expected gp-1 enqueueOK, got %v", out.result)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s2, run: func() { order = append(order, "gp-2") }}); out.result != enqueueOK {
		t.Fatalf("expected gp-2 enqueueOK, got %v", out.result)
	}
	// Global gameplay capacity (2) is now full; gameplay rejects, but disconnect still appends in FIFO order.
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s2, run: func() { order = append(order, "dropped") }}); out.result != enqueueFullGlobal {
		t.Fatalf("expected enqueueFullGlobal, got %v", out.result)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s0, run: func() { order = append(order, "disconnect-1") }}); out.result != enqueueOK {
		t.Fatalf("expected disconnect-1 enqueueOK, got %v", out.result)
	}

	batch := q.takeBatch()
	defer q.releaseBatch(batch)
	for _, item := range batch {
		if item.kind == 0 {
			continue
		}
		item.run()
	}

	want := []string{"connect-1", "gp-1", "gp-2", "disconnect-1"}
	if len(order) != len(want) {
		t.Fatalf("unexpected execution order len=%d want=%d (%v)", len(order), len(want), order)
	}
	for i := range want {
		if order[i] != want[i] {
			t.Fatalf("order[%d] = %q, want %q (full=%v)", i, order[i], want[i], order)
		}
	}
}

func TestInboxPerSessionAndGlobalCaps(t *testing.T) {
	q := newGameInbox(3, 2, 16)
	s1 := uuid.New()
	s2 := uuid.New()
	s3 := uuid.New()

	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1}); out.result != enqueueOK {
		t.Fatalf("expected s1 #1 OK, got %v", out.result)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1}); out.result != enqueueOK {
		t.Fatalf("expected s1 #2 OK, got %v", out.result)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1}); out.result != enqueueFullSession || out.sessionQueued != 2 || out.sessionCapacity != 2 {
		t.Fatalf("expected s1 #3 enqueueFullSession (2/2), got %+v", out)
	}

	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s2}); out.result != enqueueOK {
		t.Fatalf("expected s2 #1 OK, got %v", out.result)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s3}); out.result != enqueueFullGlobal || out.gameplayQueued != 3 || out.gameplayCapacity != 3 {
		t.Fatalf("expected s3 #1 enqueueFullGlobal (3/3), got %+v", out)
	}
}

func TestInboxRateLimitedWarnClock(t *testing.T) {
	q := newGameInbox(1, 1, 16)
	now := time.Unix(1000, 0)
	q.now = func() time.Time { return now }

	s1 := uuid.New()
	q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1})

	out1 := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1})
	if !out1.shouldWarn || out1.suppressed != 0 || out1.droppedTotal != 1 {
		t.Fatalf("expected first drop to warn immediately, got %+v", out1)
	}

	now = now.Add(200 * time.Millisecond)
	out2 := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1})
	out3 := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1})
	if out2.shouldWarn || out3.shouldWarn || out3.droppedTotal != 3 {
		t.Fatalf("expected drops inside interval to suppress warning, got out2=%+v out3=%+v", out2, out3)
	}

	now = now.Add(time.Second)
	out4 := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1})
	if !out4.shouldWarn || out4.suppressed != 2 || out4.droppedTotal != 4 {
		t.Fatalf("expected post-interval drop to warn with suppressed=2, got %+v", out4)
	}
}

func TestInboxTakeAndReleaseBatchAccountingDuringExecution(t *testing.T) {
	q := newGameInbox(2, 1, 16)
	s1 := uuid.New()

	var ran []int
	q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1, run: func() { ran = append(ran, 1) }})

	batch1 := q.takeBatch()
	if len(batch1) != 1 {
		t.Fatalf("expected batch1 len=1, got %d", len(batch1))
	}
	if gp, lc := q.queuedCounts(); gp != 0 || lc != 0 {
		t.Fatalf("expected queued counts reset after takeBatch while batch1 executing, got gp=%d lc=%d", gp, lc)
	}

	// Enqueue for next tick while batch1 is still executing (before releaseBatch).
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1, run: func() { ran = append(ran, 2) }}); out.result != enqueueOK || out.sessionQueued != 1 {
		t.Fatalf("expected tick-2 item to enqueue while batch1 executes, got %+v", out)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1}); out.result != enqueueFullSession {
		t.Fatalf("expected tick-2 per-session cap (1) while batch1 executes, got %+v", out)
	}

	batch1[0].run()
	q.releaseBatch(batch1)

	batch2 := q.takeBatch()
	if len(batch2) != 1 {
		t.Fatalf("expected batch2 len=1, got %d", len(batch2))
	}
	batch2[0].run()
	q.releaseBatch(batch2)

	if len(ran) != 2 || ran[0] != 1 || ran[1] != 2 {
		t.Fatalf("expected [1 2], got %v", ran)
	}
}

func TestInboxLifecycleBoundsDeduplicationCoalescingAndMemory(t *testing.T) {
	t.Run("connect and disconnect bounds", func(t *testing.T) {
		q := newGameInbox(4, 2, 4) // maxConnects = 2, maxLifecycle = 4

		// Connect slots (2 max).
		for i := range 2 {
			if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: uuid.New()}); out.result != enqueueOK || out.lifecycleQueued != i+1 {
				t.Fatalf("expected connect %d OK, got %+v", i, out)
			}
		}
		// 3rd connect hits maxConnects while leaving room (2 slots) for disconnects.
		if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: uuid.New()}); out.result != enqueueFullLifecycle {
			t.Fatalf("expected 3rd connect enqueueFullLifecycle, got %+v", out)
		}

		// Disconnecting an already-established session uses remaining lifecycle slots (up to 4 total).
		d1 := uuid.New()
		d2 := uuid.New()
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: d1}); out.result != enqueueOK {
			t.Fatalf("expected d1 OK, got %+v", out)
		}
		// Duplicate disconnect is safely deduplicated without consuming extra capacity.
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: d1}); out.result != enqueueOK || !out.deduplicated {
			t.Fatalf("expected duplicate disconnect deduplicated, got %+v", out)
		}
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: d2}); out.result != enqueueOK {
			t.Fatalf("expected d2 OK, got %+v", out)
		}
		// Now total lifecycle = 4 (2 connects + 2 disconnects); 3rd distinct disconnect must return enqueueFullLifecycle.
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()}); out.result != enqueueFullLifecycle {
			t.Fatalf("expected 3rd distinct disconnect enqueueFullLifecycle, got %+v", out)
		}

		stats := q.snapshotStats()
		if stats.rejectedConnectLifecycle != 1 || stats.rejectedDisconnectLifecycle != 1 || stats.deduplicatedDisconnects != 1 {
			t.Fatalf("unexpected stats: %+v", stats)
		}
	})

	t.Run("coalescing and bounded memory under sustained churn", func(t *testing.T) {
		const (
			maxGameplay  = 16
			maxPerSess   = 4
			maxLifecycle = 32
		)
		q := newGameInbox(maxGameplay, maxPerSess, maxLifecycle)

		// Enqueue 10,000 connect+disconnect pairs without draining; coalescing + compaction keep slice/map memory strictly bounded.
		var runs int
		for range 10000 {
			sid := uuid.New()
			if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: sid, run: func() { runs++ }}); out.result != enqueueOK {
				t.Fatalf("expected connect OK, got %+v", out)
			}
			if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: sid, run: func() { runs++ }}); out.result != enqueueOK || !out.coalesced {
				t.Fatalf("expected coalesced disconnect OK, got %+v", out)
			}
		}

		q.mu.Lock()
		itemsLen := len(q.items)
		itemsCap := cap(q.items)
		pendingConnLen := len(q.pendingConnects)
		pendingDiscLen := len(q.pendingDisconnects)
		q.mu.Unlock()

		maxCap := (maxGameplay + maxLifecycle) * 2
		if itemsLen > maxGameplay+maxLifecycle || itemsCap > maxCap {
			t.Fatalf("inbox slice exceeded memory bound: len=%d cap=%d max=%d", itemsLen, itemsCap, maxCap)
		}
		if pendingConnLen != 0 || pendingDiscLen != 0 {
			t.Fatalf("expected lifecycle maps empty after coalescing, got conn=%d disc=%d", pendingConnLen, pendingDiscLen)
		}
		if stats := q.snapshotStats(); stats.coalescedLifecycle != 10000 {
			t.Fatalf("expected 10000 coalesced pairs, got %+v", stats)
		}
		if batch := q.takeBatch(); batch != nil {
			for _, item := range batch {
				if item.kind != 0 && item.run != nil {
					item.run()
				}
			}
			q.releaseBatch(batch)
		}
		if runs != 0 {
			t.Fatalf("expected coalesced connect+disconnect pairs to skip both handlers, got %d runs", runs)
		}
	})

	t.Run("rejected churn keeps slice capacity bounded", func(t *testing.T) {
		const (
			maxGameplay  = 8
			maxLifecycle = 8
		)
		q := newGameInbox(maxGameplay, 4, maxLifecycle)
		for range 5000 {
			q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()})
		}
		q.mu.Lock()
		itemsLen := len(q.items)
		itemsCap := cap(q.items)
		q.mu.Unlock()
		if itemsLen != maxLifecycle || itemsCap > (maxGameplay+maxLifecycle)*2 {
			t.Fatalf("expected bounded rejected lifecycle queue, len=%d cap=%d", itemsLen, itemsCap)
		}
	})
}

func TestInboxConcurrentEnqueueCloseAndDrainRace(t *testing.T) {
	for range 20 {
		q := newGameInbox(1024, 1024, 2048)
		const workers = 8
		const perWorker = 50

		var mu sync.Mutex
		accepted := make(map[int]bool)

		startGate := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(workers)
		for w := range workers {
			go func(worker int) {
				defer wg.Done()
				<-startGate
				gameplaySID := uuid.New()
				for i := range perWorker {
					id := worker*perWorker + i
					sid := gameplaySID
					kind := inboxKindGameplay
					if i%7 == 0 {
						kind = inboxKindDisconnect
						sid = uuid.New()
					} else if i%11 == 0 {
						kind = inboxKindConnect
						sid = uuid.New()
					}
					out := q.enqueue(inboxItem{
						kind:      kind,
						sessionID: sid,
						run: func() {
							mu.Lock()
							delete(accepted, id)
							mu.Unlock()
						},
					})
					if out.result == enqueueOK {
						mu.Lock()
						accepted[id] = true
						mu.Unlock()
					}
				}
			}(w)
		}

		close(startGate)
		pending := q.closeAndDrain()
		wg.Wait()

		for _, item := range pending {
			if item.kind != 0 && item.run != nil {
				item.run()
			}
		}
		if len(accepted) != 0 {
			t.Fatalf("lost %d accepted items across closeAndDrain race", len(accepted))
		}
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()}); out.result != enqueueClosed {
			t.Fatalf("expected enqueueClosed after closeAndDrain, got %v", out.result)
		}
		if stats := q.snapshotStats(); stats.rejectedClosed == 0 {
			t.Fatalf("expected rejectedClosed stat incremented, got %+v", stats)
		}
	}
}

func TestInboxFaultedStateRejectsGameplayAndConnectsAcceptsDisconnects(t *testing.T) {
	q := newGameInbox(4, 2, 4)
	s1 := uuid.New()
	s2 := uuid.New()

	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1}); out.result != enqueueOK {
		t.Fatalf("expected pre-fault gameplay OK, got %+v", out)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: s2}); out.result != enqueueOK {
		t.Fatalf("expected pre-fault connect OK, got %+v", out)
	}

	q.enterFaulted()

	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1}); out.result != enqueueFaulted {
		t.Fatalf("expected gameplay rejected with enqueueFaulted, got %+v", out)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: s2}); out.result != enqueueFaulted {
		t.Fatalf("expected connect rejected with enqueueFaulted, got %+v", out)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s1}); out.result != enqueueOK {
		t.Fatalf("expected disconnect still accepted while faulted, got %+v", out)
	}
	// Duplicate disconnect remains safe while faulted.
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s1}); out.result != enqueueOK || !out.deduplicated {
		t.Fatalf("expected duplicate disconnect deduplicated while faulted, got %+v", out)
	}

	stats := q.snapshotStats()
	if stats.rejectedFaulted != 2 || stats.deduplicatedDisconnects != 1 {
		t.Fatalf("unexpected faulted stats: %+v", stats)
	}

	pending := q.closeAndDrain()
	if len(pending) != 1 || pending[0].kind != inboxKindDisconnect || pending[0].sessionID != s1 {
		t.Fatalf("expected enterFaulted to purge gameplay+connect leaving only disconnect, got %+v", pending)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s2}); out.result != enqueueClosed {
		t.Fatalf("expected enqueueClosed after closeAndDrain, got %+v", out)
	}
}

func TestInboxFaultedPurgesConnectsToReclaimDisconnectCapacity(t *testing.T) {
	q := newGameInbox(4, 2, 4) // maxConnects = 2, maxLifecycle = 4

	for range 2 {
		if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: uuid.New()}); out.result != enqueueOK {
			t.Fatalf("expected connect OK, got %+v", out)
		}
	}
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()}); out.result != enqueueOK {
		t.Fatalf("expected pre-fault disconnect #1 OK, got %+v", out)
	}
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()}); out.result != enqueueOK {
		t.Fatalf("expected pre-fault disconnect #2 OK, got %+v", out)
	}
	// Lifecycle queue is at maxLifecycle (2 connects + 2 disconnects = 4).
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()}); out.result != enqueueFullLifecycle {
		t.Fatalf("expected enqueueFullLifecycle before fault purge, got %+v", out)
	}

	q.enterFaulted()

	q.mu.Lock()
	connCount := q.connectCount
	gpCount := q.gameplayCount
	discCount := q.disconnectCount
	q.mu.Unlock()
	if connCount != 0 || gpCount != 0 || discCount != 2 {
		t.Fatalf("expected fault purge to drop connects/gameplay and keep 2 disconnects, got conn=%d gp=%d disc=%d", connCount, gpCount, discCount)
	}

	// The 2 connect slots were reclaimed and can now hold 2 more distinct disconnects.
	for i := range 2 {
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()}); out.result != enqueueOK {
			t.Fatalf("expected reclaimed slot disconnect #%d OK, got %+v", i+1, out)
		}
	}
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()}); out.result != enqueueFullLifecycle {
		t.Fatalf("expected 5th disconnect to hit maxLifecycle=4, got %+v", out)
	}
}

func TestInboxStoppingAndEmergencyStoppingAdmissionPolicy(t *testing.T) {
	t.Run("graceful stopping purges non-disconnects and admits disconnects", func(t *testing.T) {
		q := newGameInbox(4, 2, 4)
		s1 := uuid.New()
		s2 := uuid.New()
		s3 := uuid.New()

		q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1})
		q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: s2})
		q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s1})

		q.enterStopping(false)

		if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1}); out.result != enqueueStopping {
			t.Fatalf("expected enqueueStopping for gameplay during graceful stop, got %+v", out)
		}
		if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: s3}); out.result != enqueueStopping {
			t.Fatalf("expected enqueueStopping for connect during graceful stop, got %+v", out)
		}
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s2}); out.result != enqueueOK {
			t.Fatalf("expected disconnect admitted during graceful stop, got %+v", out)
		}

		// Calling enterStopping(false) never clears disconnects queued earlier.
		pending := q.closeAndDrain()
		if len(pending) != 2 || pending[0].sessionID != s1 || pending[1].sessionID != s2 {
			t.Fatalf("expected only disconnects s1 and s2 preserved, got %+v", pending)
		}
		if stats := q.snapshotStats(); stats.rejectedStopping != 2 {
			t.Fatalf("expected rejectedStopping=2, got %+v", stats)
		}
	})

	t.Run("emergency stopping rejects disconnects too and preserves existing queued items for discard count", func(t *testing.T) {
		q := newGameInbox(4, 2, 4)
		s1 := uuid.New()
		s2 := uuid.New()

		q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s1})
		q.enterStopping(true)

		// Monotone check: subsequent enterStopping(false) must not downgrade emergencyStopping.
		q.enterStopping(false)

		if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1}); out.result != enqueueStopping {
			t.Fatalf("expected enqueueStopping for gameplay in emergency stop, got %+v", out)
		}
		if out := q.enqueue(inboxItem{kind: inboxKindConnect, sessionID: s2}); out.result != enqueueStopping {
			t.Fatalf("expected enqueueStopping for connect in emergency stop, got %+v", out)
		}
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s2}); out.result != enqueueStopping {
			t.Fatalf("expected enqueueStopping for new disconnect in emergency stop, got %+v", out)
		}

		pending := q.closeAndDrain()
		if len(pending) != 1 || pending[0].sessionID != s1 || pending[0].kind != inboxKindDisconnect {
			t.Fatalf("expected pre-emergency disconnect s1 preserved for discard accounting, got %+v", pending)
		}
	})
}
