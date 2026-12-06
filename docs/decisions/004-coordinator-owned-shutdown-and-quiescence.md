# ADR 004: Coordinator-Owned Shutdown and Network Quiescence

**Status:** Implemented (`38809a9`, `f0fc9e5`)

## Context & Current Behavior

During server shutdown, hijacked WebSocket handlers run asynchronously (`wsHandler.ServeHTTP`) and publish `netevents.SessionDisconnected` in a `defer` right as each connection exits, which `Game` consumes through `gameInbox` before `events.Bus.Close()`.

In the current implementation:
* [`App.Run`](../../server/internal/app/app.go) is the sole coordinator for all stop triggers: root `ctx.Done()`, unexpected exit on `fatalErr`, and `<-game.Fatal()`.
* **Strict order:** `App.Run` stops `Network` first (`netBudget = ShutdownTimeout / 2`), checks `Network.IsQuiescent()` (`ws.isQuiescent() && httpQuiesced && unsubbed`), then stops `Game` (`gameBudget = max(ShutdownTimeout - elapsed, ShutdownTimeout - netBudget)`), and calls `bus.Close()` last.
* If `Network.IsQuiescent()` is `true` and `Network.Stop` returned `nil`, `App.Run` calls `Game.Stop` (graceful disconnect drain only). Otherwise `App.Run` returns `ErrIncompleteNetworkShutdown` and calls `Game.EmergencyStop` (discards pending inbox without running disconnect drain).
* If `Game` detects `ErrLifecycleOverflow`, `failFatal` marks `Game` *faulted* (halting gameplay/connects and draining incoming disconnects in `Game.Run`) and closes `Game.Fatal()`, letting `App.Run` shut down `Network` before closing `gameInbox`.

## Constraint / Problem Addressed

* Go's `http.Server.Shutdown` ignores hijacked WebSocket connections, so without explicit tracking (`wsHandler.wg`), WebSocket handlers could still publish `SessionDisconnected` *after* `App.Run` stopped `Game` or closed `events.Bus`.
* Sharing a single `shutdownCtx` allowed a slow `Network.Stop` to exhaust the entire deadline and starve `Game` shutdown.
* Having `Game.failFatal` close `gameInbox` directly bypassed `App` ordering and discarded in-flight WebSocket disconnects while `Network` was still running.

## Decision

Make `App.Run` the single coordinator for both graceful and fatal shutdown paths, gate normal `Game.Stop` on verified `Network.IsQuiescent()`, split `ShutdownTimeout` into explicit phase budgets, and isolate `Game`'s `faulted` state from final inbox closure.

## Alternatives Considered (Evidenced)

* **Shared single `shutdownCtx` & un-gated `game.Stop`:** Replaced in `38809a9` because a Network timeout left Game with zero time and silently ran normal cleanup as if disconnects were guaranteed.
* **Self-stopping `Game.failFatal` calling `requestStop()`:** Replaced in `f0fc9e5` because closing `gameInbox` before `Network.Stop` dropped late disconnects from active WebSockets.
* **Indefinite blocking during shutdown or generic coordinator interface:** Explicitly rejected to preserve bounded `ShutdownTimeout` and plain control flow in `App.Run`.

## Consequences & Trade-offs

* **Positive:** Graceful shutdown (`nil` return) guarantees zero WebSocket/HTTP goroutines remain able to publish before `Game` closes `gameInbox`, and `App.Run` preserves `Game.FatalErr()` even when racing with root `ctx` cancellation. Repeated/concurrent `Stop` and `EmergencyStop` calls are idempotent (`finalizeOnce`, `stopOnce`, `quiesceOnce`).
* **Trade-off / Cost:** `App.Run` and `Game.Run` carry slightly more state machinery (`faulted`, `httpQuiesced`, `unsubbed`, `EmergencyStop`). A stalled `Network.Stop` triggers emergency discard rather than waiting indefinitely for stuck handlers.

## Limitations Developers Should Understand

* Synchronous `events.Bus.Publish` callbacks and HTTP handlers that ignore `ctx.Done()` cannot be forcibly preempted in Go; if they outlive `ShutdownTimeout`, `App.Run` returns `ErrIncompleteNetworkShutdown` / `ErrIncompleteGameShutdown` within the deadline while the blocked external handler goroutine continues until it unblocks on its own.
* `EmergencyStop` deliberately skips draining pending disconnects rather than risking inconsistent state or indefinite delay after an un-quiesced `Network` timeout.

## Related Code

* [`server/internal/app/app.go`](../../server/internal/app/app.go)
* [`server/internal/network/network.go`](../../server/internal/network/network.go)
* [`server/internal/network/ws_handler.go`](../../server/internal/network/ws_handler.go)
* [`server/internal/game/game.go`](../../server/internal/game/game.go)
* [`server/internal/app/app_test.go`](../../server/internal/app/app_test.go)
