# ADR 004: Coordinator-Owned Shutdown and Network Quiescence

**Status:** Implemented (`38809a9`, `f0fc9e5`, `9b9d8c9`)

## Context & Current Behavior

During server shutdown, hijacked WebSocket handlers run asynchronously (`wsHandler.ServeHTTP`) and publish `netevents.SessionDisconnected` in a `defer` right as each connection exits, which `Game` consumes through `gameInbox` before `events.Bus.Close()`.

In the current implementation:
* [`App.Run`](../../server/internal/app/app.go) is the sole coordinator for all stop triggers: root `ctx.Done()`, unexpected exit on `fatalErr`, and `<-game.Fatal()`.
* **Strict order:** `App.Run` stops `Network` first (`netBudget = ShutdownTimeout / 2`), inspects `Network.ShutdownStatus()`, then stops `Game` (`gameBudget = max(ShutdownTimeout - elapsed, ShutdownTimeout - netBudget)`), and calls `bus.Close()` last.
* **Accurate HTTP + WS quiescence (`Network.ShutdownStatus` / `IsQuiescent`):** `Network` tracks both hijacked WebSocket connections (`wsHandler.wg`) and HTTP request handlers (`trackHTTP` + `httpWG` + `httpQuiescedCh`). Even if `httpServer.Shutdown` times out and calls `httpServer.Close()` (after which `net/http` stops tracking in-flight requests), `IsQuiescent()` and `ShutdownStatus()` continue reporting `false` (`HTTPQuiesced: false`, `ActiveHTTPRequests > 0`) on subsequent calls until every HTTP handler actually exits.
* **Explicit shutdown classification:** `Network.Stop` wraps `ErrShutdownTimeout` alongside `ErrShutdownIncomplete` when deadlines expire, distinguishing timeouts from non-timeout failures (such as listener close errors). `App.Run` surfaces `ErrNetworkShutdownTimeout` vs. `ErrIncompleteNetworkShutdown` vs. `ShutdownStatus` unwinding indicators and logs whether Network timed out, failed, or remained unwinding.
* If `Network.Stop` returns `nil` and `ShutdownStatus().Quiescent` is `true`, `App.Run` calls `Game.Stop` (graceful disconnect drain only). Otherwise `App.Run` returns `ErrIncompleteNetworkShutdown` (plus `ErrNetworkShutdownTimeout` on timeout) and calls `Game.EmergencyStop` (discards pending inbox without running disconnect drain).
* If `Game` detects `ErrLifecycleOverflow`, `failFatal` marks `Game` *faulted* (halting gameplay/connects, purging non-disconnect queue items, and draining incoming disconnects in `Game.Run`) and closes `Game.Fatal()`, letting `App.Run` shut down `Network` before closing `gameInbox`.
* **Startup-vs-shutdown race safety:** Both `Game.Run` (`runCalled`) and `Network.Run` (`started`/`stopped`) handle `Stop()` winning the race right after `Start()` without returning spurious startup errors. `Network.Ready()` signals listener readiness without polling.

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

* Synchronous `events.Bus.Publish` callbacks and HTTP handlers that ignore `ctx.Done()` cannot be forcibly preempted in Go; **a shutdown timeout guarantees only bounded waiting and honest failure/unwinding reporting, not forced goroutine termination**. If a handler outlives `ShutdownTimeout`, `App.Run` returns `ErrIncompleteNetworkShutdown` (and `ErrNetworkShutdownTimeout`) / `ErrIncompleteGameShutdown` within the deadline while the blocked handler goroutine continues unwinding asynchronously until it unblocks on its own.
* `EmergencyStop` deliberately skips draining pending disconnects rather than risking inconsistent state or indefinite delay after an un-quiesced `Network` timeout or failure.
* Note on `wsHandler.ServeHTTP` vs. `trackHTTP`: every WebSocket request passes through `trackHTTP`, so `ShutdownStatus().ActiveHTTPRequests` subtracts `ws.activeCount()` so active WebSocket sessions are not double-counted as plain HTTP requests.

## Related Code

* [`server/internal/app/app.go`](../../server/internal/app/app.go)
* [`server/internal/network/network.go`](../../server/internal/network/network.go)
* [`server/internal/network/ws_handler.go`](../../server/internal/network/ws_handler.go)
* [`server/internal/game/game.go`](../../server/internal/game/game.go)
* [`server/internal/app/app_test.go`](../../server/internal/app/app_test.go)
