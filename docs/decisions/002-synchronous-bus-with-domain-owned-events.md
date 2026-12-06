# ADR 002: Synchronous App Event Bus with Domain-Owned Leaf Contracts

**Status:** Implemented (`80c42b9`, `2eb7bba`)

## Context & Current Behavior

Cross-module runtime communication between [`internal/network`](../../server/internal/network/network.go) and [`internal/game`](../../server/internal/game/game.go) flows through [`internal/events.Bus`](../../server/internal/events/bus.go), while intra-simulation events inside `Game` flow through [`stage.EventBus`](../../server/internal/game/stage/event_bus.go).

In the current implementation:
* `internal/events.Bus` is pure standard-library Go, delivering published events synchronously on the caller's goroutine (copying matching handlers under `RLock` and invoking them after releasing the lock).
* Event payloads live in two small leaf packages owned by their respective domains: [`internal/network/events`](../../server/internal/network/events/events.go) (`SessionConnected`, `SessionDisconnected`) and [`internal/game/events`](../../server/internal/game/events/events.go) (`MoveRequested`, `StageSnapshotUpdated`, `InteractionResolved`, `ActionRejected`, etc.).
* Direct synchronous RPC is used only for `Network` -> `Auth` (`network.AuthService`).

## Constraint / Problem Addressed

* `Network` and `Game` need bidirectional communication (sessions & player inputs in; stage assignments, chat, rejections, and snapshots out) without importing each other's implementation packages and creating circular dependencies.
* Having `wsHandler` wait on a `SessionDisconnected` delivery barrier only works reliably if `bus.Publish` executes handlers synchronously before returning to the caller.

## Decision

Keep `internal/events.Bus` synchronous and transport-agnostic, keep domain event structs in leaf packages (`network/events`, `game/events`), and reserve `stage.EventBus` strictly for tick-deferred intra-simulation events inside `Game`.

## Alternatives Considered (Evidenced)

* **Direct circular imports between `network` and `game`:** Replaced in `80c42b9` when `events.Bus` was introduced (`App` now coordinates both without either module depending on the other).
* **Shared transport-shaped events in `internal/events/events.go`:** Initially implemented in `80c42b9`, then replaced in `2eb7bba` because `internal/events` ended up coupling both `network` and `game` to `internal/protocol`-shaped event structs.
* **Asynchronous worker pool on `events.Bus`:** Not implemented; why an async bus was skipped beyond synchronous delivery guarantees and keeping `gameInbox` as `Game`'s sole queue is consistent with `wsHandler.waitQuiescent()` relying on synchronous `enqueue` completion inside `Publish`. (No separate async-bus prototype existed in git history.)

## Consequences & Trade-offs

* **Positive:** Zero circular imports; `network` and `game` can be unit-tested independently by publishing/subscribing Go structs on `events.Bus`. Reentrant `Publish` and self-unsubscribe inside handlers cannot deadlock on `b.mu`. When `wsHandler`'s `defer` returns from `bus.Publish(SessionDisconnected)`, the event is guaranteed to have already attempted `gameInbox.enqueue` (or run synchronously).
* **Trade-off / Cost:** Three packages contain the word `events` (`internal/events`, `internal/network/events`, `internal/game/events`, plus `stage.EventBus`), which adds initial mental overhead for newcomers. Because `Publish` runs on the caller's goroutine, slow or blocking subscribers delay the publisher.

## Limitations & Deferred Concerns Developers Should Understand

* An in-flight `Publish` snapshots handlers *outside* `b.mu`, so unsubscribing (`unsub()`) does not wait for already-snapshotted callbacks to return; consumers like `Game` must still guard their own shutdown state (`gameInbox.mu`).
* If any external subscriber blocks indefinitely inside `bus.Publish(SessionDisconnected)`, `wsHandler.waitQuiescent` will time out at `Network.Stop(ctx)` and that goroutine remains blocked until the subscriber returns.
* **Deferred Concern 1 — Broadcast audience metadata (`Recipients []uuid.UUID`) on Game events:**
  * *Current state:* `StageSnapshotUpdated`, `PlayerJoinedStage`, `PlayerLeftStage`, and `ChatMessageBroadcast` embed `Recipients []uuid.UUID` (session IDs) computed by `Game` (`router.stageRecipients`), while `gameAdapter` iterates `Recipients` to push frames via `hub.Send` / `hub.SendSnapshot`. (Previously `Reliable bool` also crossed the boundary; commit `38809a9` replaced it with domain fact `StageSnapshotUpdated.Initial`.)
  * *Why & trade-off:* `Game` currently owns both `Stage.Players` stage membership and `sessionRegistry` (`PlayerID -> SessionID`), so computing session recipients inside `Game` keeps `Network` completely unaware of stages. Ideally, `Game` could publish stage-scoped domain facts without addressing transport session slices (for instance by having `Network` mirror stage membership or letting an audience projection live in a narrow integration layer), at the cost of duplicating stage membership state or synchronization across modules. Intentionally deferred until stage/interest-management requirements mature.
* **Deferred Concern 2 — Synchronous `gameAdapter` encoding and fan-out on `Game.Run`:**
  * *Current state:* When `Game.Run` calls `bus.Publish(...)` for snapshots or broadcasts, `gameAdapter` runs synchronously on the simulation goroutine, JSON-marshaling the `protocol.Message` once per broadcast and fanning out non-blocking channel sends (`hub.Send` / `hub.SendSnapshot`) to each recipient's send buffer.
  * *Trade-off & measurement before changing:* This keeps delivery ordering strict without extra queues/goroutines, and `client` channel sends never wait on socket I/O. However, JSON serialization and recipient fan-out consume `Game`'s tick budget as player counts grow. Do **not** add asynchronous encoder goroutines speculatively; first measure per-phase durations inside `Game.step(dt)` (`drainTickBatch`, `tickSystems`, `events.Flush`, and `broadcastSnapshots` / `bus.Publish`) alongside p95/p99 tick duration under target per-stage concurrency to establish whether serialization or fan-out actually threatens `TickRateHz` (`50 ms` budget at `20 Hz`).

## Related Code

* [`server/internal/events/bus.go`](../../server/internal/events/bus.go)
* [`server/internal/network/events/events.go`](../../server/internal/network/events/events.go)
* [`server/internal/game/events/events.go`](../../server/internal/game/events/events.go)
* [`server/internal/game/stage/event_bus.go`](../../server/internal/game/stage/event_bus.go)
