# ADR 001: Single-Writer Game Loop and Bounded `gameInbox`

**Status:** Implemented (`9ce6571`, `38809a9`, `f0fc9e5`)

## Context & Current Behavior

Each WebSocket connection runs on its own HTTP handler goroutine, while the world simulation lives in [`internal/game`](../../server/internal/game/game.go).

In the current implementation:
* `Game.Run` runs a single goroutine ticking at `TickRateHz` (`20 Hz` by default), iterating over active stages and owning all writes to `stages`, `Stage.ECS`, `Stage.Players`, `sessions`, and `tick`.
* Incoming cross-module events enter through [`gameInbox`](../../server/internal/game/inbox.go), a mutex-protected, double-buffered FIFO slice (`items` / `spare`).
* Gameplay requests are bounded at **queued-for-next-tick** level (`MaxSessionInboxSize` = `16`, `InboxBufferSize` = `256`); overflow returns correlated `ActionRejected` events (`RejectionRateLimited` or `RejectionServerBusy`).
* Session lifecycle events (`SessionConnected`, `SessionDisconnected`) have an independent bound (`LifecycleInboxSize` = `1024`, reserving `512` slots for connects), deduplicate repeat disconnects, coalesce unconsumed same-tick connect+disconnect pairs, and fail closed (`ErrLifecycleOverflow`) if a distinct disconnect overflows.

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
* **Accepted does not mean executed:** If `Game` faults or shuts down before the next tick runs, already-queued gameplay actions and unstarted connects are intentionally skipped (graceful shutdown drains disconnects only; emergency shutdown discards all pending items).
* `MaxSessionInboxSize` and `LifecycleInboxSize` are set on `game.Options` defaults (`16` and `1024`) and are not currently exposed in `internal/config` (whether they should be configurable via `.env`/CLI has not been decided yet).

## Related Code

* [`server/internal/game/inbox.go`](../../server/internal/game/inbox.go)
* [`server/internal/game/game.go`](../../server/internal/game/game.go)
* [`server/internal/game/inbox_test.go`](../../server/internal/game/inbox_test.go)
