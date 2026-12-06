package game

import (
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
)

func TestInboxFIFOLifecyclePreservedUnderSaturation(t *testing.T) {
	q := newGameInbox(2, 2)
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
	if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: s1, run: func() { order = append(order, "disconnect-1") }}); out.result != enqueueOK {
		t.Fatalf("expected disconnect-1 enqueueOK, got %v", out.result)
	}

	batch := q.takeBatch()
	defer q.releaseBatch(batch)
	for _, item := range batch {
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
	q := newGameInbox(3, 2)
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

	// Session 2 is isolated from session 1 and consumes global slot 3.
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s2}); out.result != enqueueOK {
		t.Fatalf("expected s2 #1 OK, got %v", out.result)
	}
	// Session 3 now hits the global cap (3/3).
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s3}); out.result != enqueueFullGlobal || out.gameplayQueued != 3 || out.gameplayCapacity != 3 {
		t.Fatalf("expected s3 #1 enqueueFullGlobal (3/3), got %+v", out)
	}
}

func TestInboxRateLimitedWarnClock(t *testing.T) {
	q := newGameInbox(1, 1)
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

func TestInboxTakeAndReleaseBatchIsolation(t *testing.T) {
	q := newGameInbox(2, 1)
	s1 := uuid.New()

	var ran []int
	q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1, run: func() { ran = append(ran, 1) }})

	batch1 := q.takeBatch()
	if len(batch1) != 1 {
		t.Fatalf("expected batch1 len=1, got %d", len(batch1))
	}
	// Enqueued after tick boundary starts goes to next batch, with reset per-session count.
	if out := q.enqueue(inboxItem{kind: inboxKindGameplay, sessionID: s1, run: func() { ran = append(ran, 2) }}); out.result != enqueueOK {
		t.Fatalf("expected tick-2 item to enqueue after takeBatch, got %v", out.result)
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

func TestInboxConcurrentEnqueueCloseAndDrainRace(t *testing.T) {
	for range 20 {
		q := newGameInbox(1024, 1024)
		const workers = 8
		const perWorker = 50

		var mu sync.Mutex
		accepted := make(map[int]bool)

		var wg sync.WaitGroup
		wg.Add(workers)
		for w := range workers {
			go func(worker int) {
				defer wg.Done()
				sid := uuid.New()
				for i := range perWorker {
					id := worker*perWorker + i
					kind := inboxKindGameplay
					if i%7 == 0 {
						kind = inboxKindDisconnect
					} else if i%11 == 0 {
						kind = inboxKindConnect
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

		pending := q.closeAndDrain()
		wg.Wait()

		for _, item := range pending {
			item.run()
		}
		if len(accepted) != 0 {
			t.Fatalf("lost %d accepted items across closeAndDrain race", len(accepted))
		}
		if out := q.enqueue(inboxItem{kind: inboxKindDisconnect, sessionID: uuid.New()}); out.result != enqueueClosed {
			t.Fatalf("expected enqueueClosed after closeAndDrain, got %v", out.result)
		}
	}
}
