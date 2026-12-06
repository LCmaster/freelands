# ADR 001: Single-Writer Game Loop and Bounded `gameInbox`

**Status:** Implemented (`9ce6571`, `38809a9`, `f0fc9e5`, `48cf80a`, `69ef862`)

## Context & Current Behavior

Each WebSocket connection runs on its own HTTP handler goroutine, while the world simulation lives in [`internal/game`](../../server/internal/game/game.go).

In the current implementation:
* `Game.Run` runs a single goroutine ticking at `TickRateHz` (`20 Hz` by default), iterating over active stages and owning all writes to `stages`, `Stage.ECS`, `Stage.Players`, `sessions`, and `tick`.
* Incoming cross-module events enter through [`gameInbox`](../../server/internal/game/inbox.go), a mutex-protected, double-buffered FIFO slice (`items` / `spare`).
* Gameplay requests are bounded at **queued-for-next-tick** level (`MaxSessionInboxSize` = `16`, `InboxBufferSize` = `256`); overflow returns correlated `ActionRejected` events (`RejectionRateLimited` or `RejectionServerBusy`).
* Session lifecycle events (`SessionConnected`, `SessionDisconnected`) have an independent bound (`LifecycleInboxSize` = `1024`, with `maxConnects` capped at `512` to match `Network.Options.MaxConnections = 512` headroom and leave `512` slots reserved for disconnects), deduplicate repeat disconnects, coalesce unconsumed same-tick connect+disconnect pairs, and fail closed (`ErrLifecycleOverflow`) if a distinct disconnect overflows.
* Explicit admission & active-batch policies govern fault and teardown:
  * **Faulted (`enterFaulted`):** Purges queued gameplay and unstarted connect items (`purgeNonDisconnectLocked`) so the full `maxLifecycle` capacity is reclaimed exclusively for incoming disconnects, rejects new gameplay/connects with `enqueueFaulted` -> `ActionRejected{RejectionServerBusy}`, and accepts disconnects while `App` stops `Network`.
  * **Graceful Stopping (`enterStopping(false)`):** Purges queued non-disconnects, rejects new gameplay/connects with `enqueueStopping` (without emitting `ActionRejected` onto a shutting-down bus), and continues admitting disconnects until `closeAndDrain()`.
  * **Emergency Stopping (`enterStopping(true)`):** Monotonically rejects all new admissions (including disconnects) with `enqueueStopping` while preserving already-queued disconnects so `finalizeShutdown(true)` accurately reports `discardedDisconnects`.
  * **Closed (`closeAndDrain`):** Rejects all further admissions with `enqueueClosed`.
  * **Active-batch shutdown semantics (`drainTickBatch`):**
    1. Any operation already executing runs to completion (never preempted mid-mutation).
    2. Remaining unexecuted items in the active batch: under graceful `Stop` or `Faulted`, remaining gameplay/connect items are skipped while remaining disconnects execute in FIFO order (recorded in `drainedDisconnects`); under `EmergencyStop`, execution stops immediately after the in-flight item returns and remaining items are discarded (with remaining disconnects counted in `discardedDisconnects`).
    3. Items still waiting in `gameInbox`: purged except disconnects under graceful `Stop`/`Faulted`, or discarded on `finalizeShutdown(true)` under `EmergencyStop`.
    4. Arriving disconnects while shutdown begins: admitted up to `maxLifecycle` and drained under graceful `Stop`/`Faulted`, or rejected immediately with `enqueueStopping` once `EmergencyStop` begins.

## Constraint / Problem Addressed

* Multiple concurrent HTTP/WebSocket goroutines produce player commands and connect/disconnect events simultaneously.
* An earlier implementation used an un-typed `chan func()` with a non-atomic `select` on `stopCh`, which suffered from shutdown races (closures stranded or panicking after channel drain), silent drops when the 256-slot buffer filled, noisy-neighbor starvation, and unbounded lifecycle growth if exempted from capacity checks.

## Decision

Keep mutable gameplay state strictly single-writer on `Game.Run` and serialize cross-goroutine admission through `gameInbox` under `inbox.mu`.

## Alternatives Considered (Evidenced)

* **Previous `chan func()` inbox:** Replaced in `9ce6571` because `select` between `<-stopCh` and `inbox <-` could not serialize atomically with `unsubscribe()` + `drainInbox()`, and opaque `func()` closures prevented per-session caps or client `ActionRejected` responses.
* **Per-stage worker goroutines / parallel ECS locks:** Deferred / avoided; whether multi-stage parallelism will ever be needed at higher player counts is an open future question, while single-goroutine ownership keeps gameplay systems simple today.

## Consequences & Trade-offs

* **Positive:** Zero mutexes inside `stage.Store`, `stage.Query`, or gameplay `systems/`. Causal FIFO ordering across connect -> gameplay -> disconnect is preserved within each tick. Concurrent `enqueue` vs `closeAndDrain` is race-free under `inbox.mu`.
* **Trade-off / Cost:** All active stages share one CPU core / tick loop (`tickLagWarnPercent` warns if a step exceeds `50%` of the tick interval). Rejecting overflowing disconnects fails the entire server instance closed instead of dropping cleanup silently.

## Limitations Developers Should Understand

* **Queued vs. total uncompleted work:** `gameplayCount` and `bySession` reset at `takeBatch()`, so waiting + currently executing gameplay work can reach `2 * InboxBufferSize` across tick boundaries.
* **Accepted does not mean executed:** If `Game` faults or stops before the next tick runs—or mid-batch inside `drainTickBatch` after the currently running callback finishes—unstarted gameplay actions and connects in both waiting and active batches are skipped (graceful stop/fault drains disconnects only; emergency stop discards all remaining active and waiting items); `step()` also skips tick systems, `events.Flush()`, and `broadcastSnapshots()` whenever `stopCh` closes mid-batch.
* **`LifecycleInboxSize` capacity trade-off:** `1024` allows a full wave of `MaxConnections = 512` connects plus `512` disconnects without overflow under healthy ticking. If configured smaller than active connections or overloaded by synthetic disconnect bursts before a tick drains, distinct disconnect overflow triggers fail-closed coordinator shutdown rather than unbounded queue growth or blocking `wsHandler` goroutines.
* `MaxSessionInboxSize` and `LifecycleInboxSize` are set on `game.Options` defaults (`16` and `1024`) and are not currently exposed in `internal/config` (whether they should be configurable via `.env`/CLI has not been decided yet).

## Related Code

* [`server/internal/game/inbox.go`](../../server/internal/game/inbox.go)
* [`server/internal/game/game.go`](../../server/internal/game/game.go)
* [`server/internal/game/inbox_test.go`](../../server/internal/game/inbox_test.go)
