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

## Limitations Developers Should Understand

* An in-flight `Publish` snapshots handlers *outside* `b.mu`, so unsubscribing (`unsub()`) does not wait for already-snapshotted callbacks to return; consumers like `Game` must still guard their own shutdown state (`gameInbox.mu`).
* If any external subscriber blocks indefinitely inside `bus.Publish(SessionDisconnected)`, `wsHandler.waitQuiescent` will time out at `Network.Stop(ctx)` and that goroutine remains blocked until the subscriber returns.

## Related Code

* [`server/internal/events/bus.go`](../../server/internal/events/bus.go)
* [`server/internal/network/events/events.go`](../../server/internal/network/events/events.go)
* [`server/internal/game/events/events.go`](../../server/internal/game/events/events.go)
* [`server/internal/game/stage/event_bus.go`](../../server/internal/game/stage/event_bus.go)
