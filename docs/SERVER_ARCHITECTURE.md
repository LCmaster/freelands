# Freelands — Server Architecture & Interaction Flows

Engineering reference for how the Go game server ([`server/`](../server/)) is structured, how its modules and goroutines communicate, and how player actions travel from transport frames through the ECS simulation and back.

* **Wire specification:** [docs/NETWORK_PROTOCOL.md](NETWORK_PROTOCOL.md)
* **Setup & configuration:** [server/README.md](../server/README.md)

---

## 1. Module Topology & Dependency Boundaries

Each runtime module (`logger`, `auth`, `character`, `network`, `game`, `app`) defines its own `Options` struct (or `Service`) and knows nothing about `internal/config`. Cross-module communication uses narrow 1-way interfaces (`network.AuthService`, `network.CharacterService`) or pure domain contracts published across the app-scoped `events.Bus`.

```text
                      +------------------------+
                      |  cmd/server/main.go    |  (composition root; sole consumer
                      |  loads internal/config |   of config + logger.Options)
                      +-----------+------------+
                                  |
              constructs & injects into app.New(opts, bus, netMod, gameMod)
                                  |
                                  v
                      +------------------------+
                      |      internal/app      |  Start: game -> network
                      |         App.Run        |  Stop:  network -> game -> bus
                      +------+------------+----+
                             |            |
           +-----------------+            +------------------+
           v                                                 v
+---------------------+   events.Bus   +-----------------------------------+
|  internal/network   | <============> |          internal/game            |
|                     |                |                                   |
| - http/ws handlers  |  net/events    | - Game tick loop & gameInbox      |
| - hub & client      |  game/events   | - router & sessionRegistry        |
| - gameAdapter       |                | - stage.Stage (per-stage ECS)     |
+---+--------+----+---+                | - stage.EventBus (tick-deferred)  |
    |        |    |                    | - systems (Movement,Door,Dialogue)|
    | Auth   |Char|                    +-----------------+-----------------+
    | Service|Svc |                                      |
    v        v    |                                      | embeds Character
+--------+ +------------+              +-----------------v-----------------+
|auth    | |character   |              | Leaf Contracts (no module imports)|
+---+----+ +-----+------+              | - internal/events (stdlib only)   |
    |            |                     | - internal/network/events         |
    +-----+------+                     | - internal/game/events            |
          v                            | - internal/protocol (wire JSON)   |
   +--------------+                    +-----------------------------------+
   |internal/     |  SQLite today (`dialect_sqlite.go`), PostgreSQL later
   |storage       |
   +--------------+
```

| Package | Owns | Communicates Via | Forbidden Imports |
|---|---|---|---|
| `cmd/server` | Wiring, signal handling, build `Version` | Constructs modules & calls `App.Run` | — |
| `internal/config` | `.env` / env / CLI flags (`Config.Validate`) | Returned value passed to `main` | Anything outside stdlib + flag/env libs |
| `internal/app` | Module startup, rollback, ordered teardown | Direct calls on `game`, `network`, `events.Bus` | `internal/protocol`, `internal/config`, `internal/auth` |
| `internal/events` | App-scoped synchronous pub/sub `Bus` | `events.On[T]`, `bus.Publish`, `bus.Close` | Any project package (stdlib only) |
| `internal/network` | HTTP REST (`/api/auth/*`, `/api/characters`), WS upgrade & auth/character gate, `hub`, `client`, `gameAdapter` | `network.AuthService` -> `auth`; `network.CharacterService` -> `character`; `events.Bus` <-> `game` | `internal/game` (except `internal/game/events`), `internal/config` |
| `internal/network/events` | `SessionID`, `SessionConnected` (with `character.Character`), `SessionDisconnected` | Value types on `events.Bus` | `internal/protocol`, `internal/network`, `internal/game`, `internal/auth` |
| `internal/protocol` | Wire envelopes, `Action*`, CSNN errors, JSON payloads | Used solely by `internal/network` (+ integration tests) | Any `internal/*` package |
| `internal/auth` | Account registration, Bearer sessions, `BcryptHasher` | Sync methods matching `network.AuthService`; `AccountStore` / `TokenStore` | `net/http`, `websocket`, `database/sql`, `internal/network`, `internal/game`, `internal/events` |
| `internal/character` | Persistent `Character` domain model, attribute rules, `Service` & `Repository` | Sync methods matching `network.CharacterService`; value snapshots on `SessionConnected` & `stage.Player` | `net/http`, `websocket`, `database/sql`, `internal/network`, `internal/game`, `internal/events` |
| `internal/storage` | Shared ANSI SQL repositories, embedded migrations, dialect adapter | Implements `auth.AccountStore`, `auth.TokenStore`, `character.Repository` | `net/http`, `internal/network`, `internal/game`, `internal/config` |
| `internal/game` | Simulation loop, `gameInbox`, `sessionRegistry`, `router`, snapshots | `events.Bus` (`network/events`, `game/events`); `stage.EventBus` | `internal/protocol`, `internal/network`, `internal/auth`, `internal/config` |
| `internal/game/events` | Inbound `*Requested`, outbound facts, `EntityView`, `RejectionCode` | Value types on `events.Bus` | `internal/protocol`, `internal/network`, `internal/game` |
| `internal/game/stage` | Stage catalog loader, `stage.Player` glue, ECS `Store`/`Query`, `Transform`, `stage.EventBus` | Mutated synchronously by `game` / `systems`; emits `stage.*Event` | `internal/events`, `internal/network`, `internal/protocol`, `internal/game/events` |
| `internal/game/systems` | Gameplay logic (`Movement`, `Door`, `Dialogue`) | Called by `game.router` and `Game.tickSystems`; emits onto `s.Events` | `internal/events`, `internal/network`, `internal/protocol`, `internal/game/events` |
| `internal/logger` | Structured `log/slog` wrapper with typed fields | Passed explicitly via `Options.Logger` | Any `internal/*` package |

---

### Identity Model: Character, Player, and ECS Entity

Freelands keeps persistent character identity strictly separate from live ECS entities:

* **`Character` (`internal/character`):** Persistent, account-owned domain data (`CharacterID`, `OwnerID`, `Name`, attributes, respecialization cooldown) persisted via `character.Repository` and managed over `/api/characters`.
* **ECS `Entity` (`stage.EntityID` in `Stage.ECS`):** Ephemeral runtime representation of a character (or NPC/object) inside a single `Stage`'s ECS world (holding `Transform`, `MovementComponent`, `HealthComponent`, etc.). Its UUID is generated fresh on `Stage.AddPlayer` (`uuid.New()`) and is distinct from `CharacterID`; `Stage.RemovePlayer` destroys the ECS entity and clears `Player.EntityID` (`uuid.Nil`).
* **`Player` (`stage.Player`):** The runtime glue binding persistent `character.Character` data to its live ECS `EntityID` inside a `Stage`. `playerSession` holds `*stage.Player` across stage transitions so persistent character identity survives while the ephemeral ECS entity is torn down and recreated per stage.

---

## 2. Composition Root, Startup & Ordered Shutdown

### Construction (`server/cmd/server/main.go`)

1. `config.Load()` parses `.env` / `server/.env`, environment variables, and CLI flags, then validates invariants (`DB_DRIVER`, `DB_DSN`, etc.).
2. `logger.New(...)` builds the root logger; each module receives `log.WithModule("<name>")`.
3. `storage.Open(...)` (when `DB_DRIVER=sqlite`) opens SQLite in WAL mode, runs embedded forward-only checksum-verified migrations (`0001_init_auth.sql`, failing on modified applied migrations, `NULL`/empty checksums, or unknown future versions while transactionally upgrading legacy `schema_migrations` tables by marking pre-existing rows `'legacy-unverified'`), prunes expired sessions, and registers `defer db.Close()` so the DB closes strictly after `App.Run` completes teardown. (`DB_DRIVER=memory` uses `auth.NewInMemory` outside production.)
4. `events.NewBus()` creates the shared app-scoped bus.
5. `auth.New(...)` (or `auth.NewInMemory(...)` for `DB_DRIVER=memory`) wires the selected `AccountStore` / `TokenStore` with `auth.NewBcryptHasher(0)` (`bcrypt.DefaultCost`; `nil` hasher also defaults to bcrypt).
6. `network.New(opts, bus, authSvc)` configures REST routes, builds `hub`, `wsHandler`, and `gameAdapter`, and **subscribes `gameAdapter`'s outbound handlers to `bus` immediately**. It does not open a socket yet.
7. `game.New(opts, bus)` builds `sessionRegistry`, `stage.EventBus`, `systems`, `router`, and `gameInbox`, and wires internal `stage.On(gameEvents, g.handleStageTransition)`. **`Game` does not subscribe to `events.Bus` in `New()`.**
8. `app.New(opts, bus, netMod, gameMod)` validates non-nil dependencies and `ShutdownTimeout > 0`.

### Startup & Teardown Timeline (`internal/app/app.go`)

```text
  App.Run(ctx)
   |
   +--> 1. game.Start(ctx)
   |       - LoadCatalog(dataDir) + ResolveStage(defaultStage)
   |       - Attach s.Events = g.events, Seal() stage.EventBus
   |       - subscribeLocked() attaches 8 inbound handlers to events.Bus
   |       [on failure: bus.Close(), return error]
   |
   +--> 2. go game.Run(gameCtx)          (20 Hz ticker loop)
   |
   +--> 3. network.Start(ctx)            (net.Listen TCP + record uptime)
   |       [on failure: network.Stop(rollbackCtx) -> game.Stop(rollbackCtx) -> cancelGame -> wait gameDone -> bus.Close()]
   |
   +--> 4. go network.Run(netCtx)        (httpServer.Serve)
   |
   |    ... running until <-ctx.Done(), <-fatalErr, or <-game.Fatal() ...
   |
   +--> 5. network.Stop(netStopCtx)         (netBudget = ShutdownTimeout/2)
   |       - transitions state = stopped (closes any racing Start listener & rejects future Start)
   |       - beginHTTPShutdown() (trackHTTP rejects new HTTP 503) + wsHandler.beginShutdown() (503, cancelStop, CloseAll)
   |       - httpServer.Shutdown(netStopCtx) (on err -> httpServer.Close())
   |       - wsHandler.waitQuiescent(netStopCtx) + waitHTTPQuiescent(netStopCtx)
   |       - detach & call unsubs (unsubbed=true) -> close listener
   |       - ShutdownStatus().Quiescent == true only when ws.isQuiescent() && httpQuiesced && isHTTPDrained() && unsubbed
   |       - wraps ErrShutdownTimeout on context.DeadlineExceeded (not context.Canceled) alongside ErrShutdownIncomplete
   |
   +--> 6. Game shutdown (gameBudget = max(remaining, ShutdownTimeout - netBudget))
   |       [IF Network reached quiescence (netStatus.Quiescent == true && Stop == nil)]:
   |         - game.Stop(gameStopCtx) -> enterStopping(false) (purge non-disconnects; admit disconnects) -> requestStop -> finishShutdownOnce():
   |           a) g.unsubscribe()           (detaches from events.Bus)
   |           b) g.inbox.closeAndDrain()   (atomic lock handoff)
   |           c) execute inboxKindDisconnect items ONLY (skips gameplay + unprocessed connects)
   |           d) g.events.Close() -> close(stoppedCh)
   |       [ELSE Network timed out / failed / still unwinding]:
   |         - wrap ErrIncompleteNetworkShutdown (+ ErrNetworkShutdownTimeout on timeout); log reason & ShutdownStatus
   |         - game.EmergencyStop(gameStopCtx) -> enterStopping(true) (reject all new items) -> requestStop -> finishShutdownOnce():
   |           a) g.unsubscribe() -> g.inbox.closeAndDrain()
   |           b) DISCARD all pending inbox items (log discarded disconnects; skip drain)
   |           c) g.events.Close() -> close(stoppedCh)
   |
   +--> 7. bus.Close() -> drain extra fatalErr / Game.FatalErr() -> errors.Join(...)
```

Note why `App.Run` coordinates all triggers through this single shutdown path and gates normal `game.Stop` on `network.ShutdownStatus()`:
* `http.Server.Shutdown` ignores hijacked WebSocket connections (and stops tracking connections once `httpServer.Close()` is called after a timeout), so [`Network`](../server/internal/network/network.go) tracks HTTP requests (`trackHTTP` + `httpWG`) alongside [`wsHandler`](../server/internal/network/ws_handler.go)'s tracked WebSocket handlers (`activeConns` + `wg`). `Network.IsQuiescent()` / `ShutdownStatus()` require WS quiescence, clean `httpServer.Shutdown` + HTTP handler WaitGroup drain, listener closure, and bus unsubscription completion — never false-reporting quiescence on a subsequent `Stop` while handlers are still unwinding.
* **Fatal Game conditions stay coordinator-driven:** `Game.failFatal(err)` does **not** self-close `gameInbox` or prematurely exit `Game.Run`. Instead it sets `Game.faulted`, transitions `gameInbox` to faulted mode (purging dead queued connects and gameplay to reclaim full `LifecycleInboxSize` headroom for disconnects), and closes `Game.Fatal()`. While `App` stops `Network`, `Game.Run` halts gameplay simulation and continuously drains incoming disconnects (`drainDisconnectsOnly()`). Only after `Network` stops (or times out) does `App` call `Game.Stop` or `Game.EmergencyStop` to close `gameInbox` and finalize `Game`.
* Network receives `netBudget = ShutdownTimeout / 2`. Game receives `max(ShutdownTimeout - elapsed, ShutdownTimeout - netBudget)` so a stalled Network shutdown never starves Game with an already-expired context. `Network.Start`/`Stop` enforce one-shot transitions (`idle -> starting -> started -> stopped`): a stopped `Network` rejects future `Start` with `ErrAlreadyStopped`, concurrent/duplicate `Start` returns `ErrAlreadyStarted`, and a `Start` that loses a race with `Stop` closes its listener cleanly. Both `Network.Run` and `Game.Run` handle `Stop()` winning the race right after `Start()` without returning spurious startup errors.
* Normal `Game.Stop` only runs if `Network.Stop` returns `nil` and `Network.ShutdownStatus().Quiescent` is `true`; otherwise `App.Run` enters `Game.EmergencyStop` and returns `ErrIncompleteNetworkShutdown` (wrapping `ErrNetworkShutdownTimeout` on deadline expiry, while explicit `context.Canceled` and non-timeout errors stay distinguishable without `ErrNetworkShutdownTimeout`). A shutdown timeout guarantees bounded waiting and honest failure/unwinding reporting, never forced preemption of externally blocked HTTP or bus callbacks, which continue unwinding until they return on their own. All shutdown finalization paths (`finalizeOnce`, `stopOnce`, `quiesceOnce`, `httpQuiesceOnce`) are idempotent under repeated or concurrent calls.

---

## 3. Two-Scope Event Model & Protocol Adapter Boundary

Freelands intentionally isolates two separate event scopes plus one translation adapter:

### A. App-Scoped Bus (`internal/events/bus.go`)

* Pure stdlib synchronous pub/sub keyed by concrete Go event type (`reflect.TypeFor[T]()`).
* `events.On[T](bus, fn)` appends a typed wrapper under `b.mu.Lock()` and returns an idempotent `sync.Once` unsubscribe closure.
* `bus.Publish(evt)` snapshots matching handlers into a fresh slice under `b.mu.RLock()`, releases `RLock()`, and invokes handlers **outside any lock**.
  * *Consequence 1:* Nested `Publish` and unsubscribes inside handlers never deadlock.
  * *Consequence 2:* An in-flight `Publish` that already snapshotted a handler can still invoke that handler concurrently while `game.unsubscribe()` is running — which is why `Game` serializes `enqueue` and `closeAndDrain` inside `gameInbox.mu`.

### B. Domain-Owned Contracts & `network/adapter.go` (`adapter_*.go`)

* [`server/internal/network/events/events.go`](../server/internal/network/events/events.go): owns `SessionID = uuid.UUID`, `SessionConnected` (carrying `AccountID` and the selected `character.Character`), and `SessionDisconnected`. `game` understands sessions via opaque `SessionID`s plus the persistent `Character` bound into `stage.Player`.
* [`server/internal/game/events/events.go`](../server/internal/game/events/events.go): owns all gameplay requests (`StageLoadedRequested`, `MoveRequested`, `ChatRequested`, `DoorOpenRequested`, `DoorCloseRequested`, `NPCTalkRequested`) and gameplay facts (`StageLoadAssigned`, `StageSnapshotUpdated`, `PlayerJoinedStage`, `PlayerLeftStage`, `ChatMessageBroadcast`, `MoveResolved`, `InteractionResolved`, `ActionRejected`), plus domain types `InteractionAction` (`InteractionDoorOpen`, `InteractionDoorClose`, `InteractionNPCTalk`, used on both `InteractionResolved.Action` and `InteractableView.Action`) and `RejectionCode`. Requests carry an opaque `CorrelationID string` (never tied to WebSocket JSON). Broadcast facts carry explicit `Recipients []uuid.UUID` computed inside `game`. `StageSnapshotUpdated.Initial` signals an authoritative stage-entry snapshot (carrying `LocalEntityID` for the recipient's live ECS entity) vs a periodic tick snapshot; transport delivery (`hub.Send` vs `hub.SendSnapshot`) is decided by `gameAdapter`.
* [`server/internal/network/adapter.go`](../server/internal/network/adapter.go) (and `adapter_*.go`): the **only** adapter files allowed to translate between `internal/protocol` wire JSON and `internal/game/events`.
  * **Inbound (`handleInbound`):** checks `msg.Type == MsgRequest`, rejects duplicate `session.handshake` with `ErrAlreadyHandshaked` (`2002`) and unknown actions with `ErrUnknownAction` (`1201`), decodes JSON payloads (`protocol.DecodePayload`), parses UUIDs, and publishes pure `gameevents.*Requested`.
  * **Outbound (`subscribe`):** translates each `gameevents.*` fact into a `protocol.Message` **once** before iterating over `Recipients`, routing `StageSnapshotUpdated{Initial: true}` to reliable `hub.Send` and periodic snapshots (`Initial: false`) to droppable latest-wins `hub.SendSnapshot`. `InteractionResolved.Action` and `InteractableView.Action` are explicitly mapped via `mapInteractionAction`; unsupported `InteractionAction` values log an error (and send `ErrInternal` `5000` when correlated on `InteractionResolved`, or omit invalid interactable metadata from snapshots) rather than emitting arbitrary wire action names.

### C. Game-Scoped Deferred Bus (`internal/game/stage/event_bus.go`)

* Owned exclusively by `Game` (`g.events`) and shared across every `Stage` via `s.Events = g.events`.
* Subscribers are registered at construction time (`stage.On(gameEvents, g.handleStageTransition)`) and `g.events.Seal()` locks registration before ticks begin.
* Systems emit domain events (`MovementStartedEvent`, `DoorOpenedEvent`, `DoorClosedEvent`, `DoorLockedEvent`, `NPCSpokeEvent`, `StageTransitionEvent`) via `s.Events.Emit(evt)`. Events sit in an internal queue until the end of the current simulation tick (`g.events.Flush()`), where they are processed in waves (up to `maxFlushWaves = 64` to panic fast on accidental cycles).

---

## 4. Concurrency Model, Thread Ownership & Simulation Loop

### Goroutine & Lock Ownership Map

```text
  Goroutine Class                 Owns / Executes                     Locks Acquired (Order)
  --------------------------------------------------------------------------------------------
  HTTP/REST Handlers (net/http)   authHandler -> auth.Service         auth stores -> hub.mu (logout)
                                                                      [never holds hub.mu across I/O]

  WS Conn Goroutine (1/conn)      wsHandler.ServeHTTP                 wsHandler.mu (trackConn)
                                    -> authenticate (5s timer)        hub.mu (Add / Remove)
                                    -> client.readPump                events.Bus.mu (RLock -> release)
                                    -> adapter.handleInbound          gameInbox.mu (enqueue)

  WS Write Goroutine (1/conn)     client.writePump                    ctx / channel select only
                                    -> priority: reliable > snapshots client.conn.Write (writeTimeout)

  Game Simulation Goroutine (1)   Game.Run -> step(dt)                Game.mu (lifecycle transitions)
                                    - EXCLUSIVE unsynchronized        gameInbox.mu (takeBatch / releaseBatch)
                                      owner of:                       stage.EventBus.mu (Flush wave pop)
                                      g.stages, g.sessions,           events.Bus.mu (RLock -> release)
                                      g.router, g.tick, ECS Stores
```

### Bounded Atomic `gameInbox` (`server/internal/game/inbox.go`)

All asynchronous events destined for `Game` enter a single mutex-protected, double-buffered FIFO slice (`items` / `spare`):

1. **Single ordered slice:** Connect, gameplay, and disconnect events preserve strict causal arrival order within a tick (for example, `SessionConnected` -> `StageLoadedRequested` -> `MoveRequested` -> `SessionDisconnected`).
2. **Exact gameplay accounting (`gameplayCount` and `bySession`):** Counters track **queued gameplay items waiting in `items` for the next tick** (reset on `takeBatch()`, NOT including the currently executing batch). Therefore, across one executing tick batch plus waiting items, uncompleted gameplay work is bounded to `<= 2 * maxGameplay` (`Options.InboxBufferSize`, default `256`). Each session is capped at `Options.MaxSessionInboxSize` queued items waiting for the next tick (default `16`, clamped `<= InboxBufferSize`) to isolate noisy neighbors.
3. **Bounded lifecycle admission & overload policy:**
   * Network enforces a concurrent WebSocket admission bound via `Options.MaxConnections` (default `512`, returning HTTP `503` when full).
   * `gameInbox` enforces an independent bounded lifecycle budget via `Options.LifecycleInboxSize` (default `1024`, reserving `maxConnects = maxLifecycle/2 = 512` for queued connects so pending disconnects are never crowded out by connects). Total live queue entries never exceed `maxGameplay + maxLifecycle`, with slice backing capacity bounded to `<= 2*(maxGameplay + maxLifecycle)`.
   * **Deduplication & coalescing:** Duplicate disconnects for the same `SessionID` within a tick are idempotently deduplicated; an unconsumed same-tick connect+disconnect pair for the same `SessionID` is coalesced via tombstoning with in-place compaction (`compactLocked`) preserving causal order of remaining entries.
   * **`SessionConnected` overflow:** returns `enqueueFullLifecycle`, logs a rate-limited `Warn`, and publishes `ActionRejected{RejectionServerBusy}` outside `inbox.mu`.
   * **`SessionDisconnected` overflow (fail-closed, coordinator-driven):** cannot be silently dropped or block Network handlers; returns `enqueueFullLifecycle`, logs an `Error`, and calls `failFatal(ErrLifecycleOverflow)`. `Game` enters faulted mode (`faulted = true`, calling `purgeNonDisconnectLocked` to clear dead queued connects/gameplay and reclaim full `maxLifecycle` capacity for disconnects, rejecting new gameplay & connects with `enqueueFaulted` -> `ActionRejected{RejectionServerBusy}`, halting simulation ticks) and closes `Game.Fatal()` so `App` initiates coordinated `Network -> Game -> Bus` shutdown while `Game.Run` drains disconnects (`drainDisconnectsOnly()`).
   * **Stopping & post-closure semantics (`enqueueStopping`, `enqueueClosed`):** Graceful `Game.Stop` calls `enterStopping(false)` (purging queued connects/gameplay, rejecting new gameplay/connects with `enqueueStopping`, and admitting late disconnects), whereas `Game.EmergencyStop` calls `enterStopping(true)` (monotonically rejecting all new admissions including disconnects while keeping existing queued items intact for discard accounting). Being accepted into `gameInbox` means an event entered the queue before `stopping`/`closed`, not that gameplay execution is guaranteed if `Game` subsequently faults or stops before the next tick runs (if `stopCh` closes mid-batch during `step()`, tick systems, `events.Flush()`, and snapshots are skipped). Post-closure admissions return `enqueueClosed`, increment `rejectedClosed`, never publish onto a closing/closed bus, and log at `Warn` (lifecycle) or `Debug` (gameplay).
4. **Gameplay backpressure:** Overflowing gameplay requests never block WS reader goroutines and never publish while holding `inbox.mu`; `Game.enqueueGameplay` emits `gameevents.ActionRejected` (`RejectionRateLimited` -> `1301`, or `RejectionServerBusy` -> `5001`) and rate-limits `Warn` logs to at most once per `1s` (reporting `dropped_total` and `suppressed`).
5. **Double-buffered tick batches & active-batch shutdown policy:** `takeBatch()` atomically swaps `items` and `spare` while resetting all queued counters. Items arriving while `drainTickBatch()` executes stay buffered for the next tick rather than starving the tick loop. `releaseBatch()` calls `clear(batch)` so stale closures are GC-eligible. Inside `drainTickBatch()`, an item already executing always runs to completion; between items, `EmergencyStop` halts immediately (counting remaining active disconnects in `discardedDisconnects`), while graceful `Stop` or `faulted` mode skips remaining active-batch gameplay/connect items and executes remaining active-batch disconnects in FIFO order.

### Tick Pipeline (`Game.step(dt)` at `GAME_TICK_RATE_HZ`, default `20 Hz`)

1. **`g.drainTickBatch()`:** skips any coalesced tombstones (`kind == 0`) and runs each queued item in FIFO order:
   * `SessionConnected` -> `Game.handleConnect`: allocates `*playerSession` (`sessionStateStageLoading`) wrapping the `character.Character` in `&stage.Player{Character: evt.Character}` (`EntityID = uuid.Nil`), evicts any older session for the same character via `sessions.add`, and publishes `StageLoadAssigned` for `defaultStage`.
   * Gameplay requests (`stage.loaded`, `player.move`, `chat.message`, `door.open`, `door.close`, `npc.talk`) -> `router.handle*`: verifies session + `sessionStateStageLoaded` (for in-stage actions); `handleStageLoaded` binds `sess.player` to a new runtime ECS entity via `s.AddPlayer` and publishes initial `StageSnapshotUpdated{Initial: true, LocalEntityID: avatarID}` + `PlayerJoinedStage`; in-stage actions execute systems (`Movement`, `Door`, `Dialogue`) and publish domain responses/broadcasts (`MoveResolved`, `InteractionResolved`, `ChatMessageBroadcast`, or `ActionRejected`).
   * `SessionDisconnected` -> `Game.handleDisconnect`: removes session via `sessions.removeBySession`, calls `RemovePlayer` (destroying the ECS entity and clearing `Player.EntityID`), and publishes `PlayerLeftStage` to remaining stage players.
2. **Active stage tick (`g.tickSystems`):** increments `g.tick`, skips stages where `!s.IsActive()` (`len(s.Players) == 0`), and ticks `systems.Movement.Tick(s, dt)` across entities matching `movingQuery` (`MovementComponent` + `Transform`).
3. **`g.events.Flush()`:** dispatches deferred `stage.EventBus` events emitted during steps 1–2 (for instance `StageTransitionEvent`).
4. **`g.broadcastSnapshots()`:** for each active stage with loaded sessions, queries all entities having `IdentityComponent` + `Transform` (`buildStageEntities`), projects only client-safe views (`InteractableView`, `DoorView` — keeping `LockComponent`, `PortalComponent`, and `DialogueComponent` server-only), and publishes `StageSnapshotUpdated{Initial: false}` once per stage.

---

## 5. End-to-End Player Interaction Flows

### Flow 1: Auth + WebSocket Connect + Stage Load

```text
Client                    authHandler / auth.Service      wsHandler / hub / client         events.Bus              Game (inbox -> step -> router)
  | -- POST /api/auth/login -> |                                |                              |                              |
  | <- 200 { token, ... } ---- |                                |                              |                              |
  |                             (WS upgrade + 5s auth timer)    |                              |                              |
  | === req: session.handshake {token, character_id} =========> |                              |                              |
  |                            ValidateToken + GetByIDAndAccount|                              |                              |
  |                                                             |-- hub.Add(c)                 |                              |
  |                                                             |-- start client.run()         |                              |
  | <== resp: session.handshake ==============================  |                              |                              |
  |                                                             |-- Publish(SessionConnected)->|                              |
  |                                                             |   (with Character)           |-- enqueueLifecycle(connect)->|
  |                                                             |                              |                    [next tick: handleConnect]
  |                                                             |                              |                    wrap in stage.Player (EntityID=nil)
  |                                                             |                              |                    set state = StageLoading
  |                                                             |   gameAdapter.subscribe <----|-- Publish(StageLoadAssigned)-|
  | <== evt: stage.load (reliable) ===========================  |                              |
  |   [client loads 3D stage]                                   |                              |
  | === req: stage.loaded ===================================>  |-- gameAdapter.handleInbound  |                              |
  |                                                             |-- Publish(StageLoadedReq)--->|-- enqueueGameplay ---------->|
  |                                                             |                              |                    [next tick: handleStageLoaded]
  |                                                             |                              |                    s.AddPlayer (new EntityID) -> StageLoaded
  | <== evt: snapshot (Initial: true, LocalEntityID, Reliable)= |<- gameAdapter.subscribe <----|-- Publish(StageSnapshotUpdated{Initial:true})
  | <== evt: player.joined (to other loaded players in stage) = |<- gameAdapter.subscribe <----|-- Publish(PlayerJoinedStage) |
  |                                                             |                              |
  | <== evt: snapshot (20 Hz, Initial: false, Latest-wins) ===  |<- gameAdapter.subscribe <----|-- [step() step 4: broadcastSnapshots]
```

Key invariants in this flow:
* A client cannot publish any gameplay action before `session.handshake` succeeds (`wsHandler.authenticate` validates `protocol_version`, Bearer `token`, and `character_id` ownership, replying with `ErrHandshakeRequired = 2001`, `ErrInvalidPayload = 1002` for invalid `character_id` syntax/nil UUID, `ErrUnauthorized = 2003`, or `ErrAuthTimeout = 2004`).
* After `SessionConnected`, the player is held in `sessionStateStageLoading` until the client sends `stage.loaded` matching `pendingStageID`; any premature gameplay action is rejected with `RejectionInvalidStageState` (`3001`), and other players do not receive `player.joined` until spawn completes and `local_entity_id` is delivered on the initial snapshot.

---

### Flow 2: Cross-Stage Portal Transition via `stage.EventBus`

Portal doors demonstrate why `Game` separates immediate tick-input handling from tick-end deferred `stage.EventBus` flushes: mutating `s.Players` and stage membership happens **outside** active `systems.Door` iteration.

```text
Client             gameAdapter              Game.step() / router            systems.Door             stage.EventBus         Game.handleStageTransition
  | == door.open ===> |                            |                              |                        |                          |
  |                   |-- DoorOpenRequested ------>| (queued in gameInbox)        |                        |                          |
  |                                                |                              |                        |                          |
  |                        [Step 1: drainTickBatch]|                              |                        |                          |
  |                                                |-- handleDoorOpen ----------->|                        |                          |
  |                                                |                              |-- ResolveInteractable  |                          |
  |                                                |                              |-- has PortalComponent! |                          |
  |                                                |                              |-- Emit(StageTransition)|                          |
  |                                                |<-- return nil ---------------|                        |                          |
  | <== resp: door.open {success:true} <-----------|-- Publish(InteractionResolved)                        |                          |
  |                                                |                                                       |                          |
  |                        [Step 2: tickSystems]   |  Movement.Tick advances entities on old stage         |                          |
  |                                                |                                                       |                          |
  |                        [Step 3: events.Flush]  |------------------------------------------------------>|                          |
  |                                                |                                                       |-- StageTransitionEvent ->|
  |                                                |                                                       |     FromStage.RemovePlayer
  |                                                |                                                       |     (destroys ECS entity, clears Player.EntityID)
  | <== evt: player.left (to remaining players on FromStage) <---- gameAdapter <-- bus.Publish(PlayerLeftStage) ----------------------|
  |                                                |                                                       |     state = StageLoading
  |                                                |                                                       |     set pendingStage/Spawn
  | <== evt: stage.load (new StageID, new StageName) <------------ gameAdapter <-- bus.Publish(StageLoadAssigned) --------------------|
```

The destination stage does **not** spawn the player's new ECS entity until the client finishes loading the new scene and sends `stage.loaded` for the new `StageID` (resuming Flow 1 from `stage.loaded` with a fresh `local_entity_id`). Note that `step 4` (`broadcastSnapshots`) on the transition tick no longer includes the transitioning player on `FromStage` because `RemovePlayer` already ran in step 3.

---

### Flow 3: Error, Backpressure & Overload Paths

Requests can fail or be throttled at four distinct boundaries, each preserving `request_id` correlation where applicable and keeping simulation locks unblocked:

1. **Network / Wire Decode Gate (`wsHandler.authenticate`, `client.readPump`, `gameAdapter.handleInbound`):**
   * Unauthenticated bad envelope / non-handshake request -> `writeDirectMsg` returns `ErrInvalidMessage` (`1001`) / `ErrHandshakeRequired` (`2001`).
   * Post-handshake invalid JSON, invalid `msg.Type`, duplicate `session.handshake` (`ErrAlreadyHandshaked = 2002`), unknown `action` (`ErrUnknownAction = 1201`), malformed payload (`ErrInvalidPayload = 1002`), or bad UUID -> `gameAdapter.handleInbound` / `client.readPump` replies directly on `hub.Send(sessionID, ...)` without touching `events.Bus` or `game`.
2. **Simulation Inbox Backpressure (`Game.enqueueGameplay` + `gameInbox.enqueue`):**
   * Runs synchronously on the publisher's goroutine when `events.Bus` invokes `Game`'s handler:
   * If session pending gameplay requests >= `Options.MaxSessionInboxSize` (default `16`): `enqueueFullSession` -> `Game` logs rate-limited `Warn` (`1s`) and publishes `ActionRejected{RejectionRateLimited}` -> `gameAdapter` sends `ErrRateLimited` (`1301`) with matching `request_id`.
   * If total pending gameplay requests >= `Options.InboxBufferSize` (default `256`): `enqueueFullGlobal` -> `Game` logs rate-limited `Warn` (`1s`) and publishes `ActionRejected{RejectionServerBusy}` -> `gameAdapter` sends `ErrServerBusy` (`5001`) with matching `request_id`.
   * `SessionConnected` and `SessionDisconnected` use `Options.LifecycleInboxSize` (default `1024`) instead of gameplay capacity, deduplicate/coalesce safely, and never drop disconnects silently (`SessionConnected` overflow -> `ActionRejected{RejectionServerBusy}`; `SessionDisconnected` overflow -> fail-closed `ErrLifecycleOverflow`).
3. **Domain Guards & Gameplay Failures (`router` & `systems`):**
   * `router.requireActiveStage`: session still in `sessionStateStageLoading` -> `RejectionInvalidStageState` (`3001`); missing stage -> `RejectionStageNotFound` (`3002`).
   * `router.rejectDomainErr`: maps typed stage errors (`ErrCannotMove` -> `4101`, `ErrEntityNotFound` -> `3101`, `ErrNotInteractable` -> `4201`, `ErrOutOfRange` -> `4202`, unexpected -> `ErrInternal` `5000`).
   * Expected gameplay outcomes like locked doors (`*stage.DoorLockedError` in `router.handleDoorOpen`) return a normal action `response` with `Success: false` and `Message` (`stage.DoorLockedEvent` is also emitted on `stage.EventBus`), rather than an `error` envelope.
4. **Outbound Slow-Client Protection (`client.go`):**
   * `client.snapshots` is a 1-slot channel (`sendSnapshot`): if full, the older unconsumed snapshot is evicted and replaced by the latest tick's snapshot.
   * `client.reliable` is a bounded channel (`SERVER_WS_SEND_BUFFER_SIZE`, default `64`): if a slow client cannot drain reliable frames (`response`, `stage.load`, `player.joined`, `player.left`, `chat.message`, `error`), `client.send` logs a warning and triggers `c.close()`, tearing down the slow socket rather than growing memory without bound.

---

### Flow 4: Disconnect, Kick-Old Account Eviction & Graceful Shutdown

```text
  Case A: Second WS login kicks older socket (same AccountID)
  ------------------------------------------------------------
  conn2 authenticates ---> hub.Add(c2): swaps byAccount[acc]=c2, deletes c1,
                           calls c1.closeWith(1008, "logged in from another location")
                      ---> wsHandler publishes SessionConnected{c2}
                             [on tick: sessions.add(c2) sees prev c1 for playerID,
                              calls removePlayerFromStage(c1) immediately!]
  c1 readPump exits   ---> wsHandler defer: hub.Remove(c1) (no-op for byAccount)
                      ---> wsHandler publishes SessionDisconnected{c1}
                             [on tick: sessions.removeBySession(c1) returns nil
                              OR only cleans up if byPlayer[pid] == c1 -> c2 untouched!]

  Case B: HTTP Logout
  -------------------
  POST /api/auth/logout -> auth.Service.Logout(token) -> hub.DisconnectAccount(accID)
                        -> c.closeWith(1000, "logged out") -> WS closes -> SessionDisconnected

  Case C: Graceful Shutdown (SIGINT / SIGTERM, Network Quiescent)
  ----------------------------------------------------------------
  App.Run -> network.Stop(netStopCtx):
    1. state = stopped (rejects future Start & closes any racing Start listener);
       beginHTTPShutdown() (503, httpWG) & wsHandler.beginShutdown() (503, cancelStop, CloseAll, wg)
    2. httpServer.Shutdown(netStopCtx) (on err -> httpServer.Close())
    3. wsHandler.waitQuiescent(netStopCtx) (waits for ALL WS defers to publish
       SessionDisconnected) + waitHTTPQuiescent(netStopCtx) -> unsub gameAdapter -> close listener
  App.Run (verified netStatus.Quiescent == true && netStopErr == nil) -> game.Stop(gameStopCtx):
    1. enterStopping(false) (purges non-disconnects; admits late disconnects), close stopCh ->
       in-flight batch item completes, remaining active/pending non-disconnects skipped -> finishShutdownOnce():
    2. g.unsubscribe() -> pending := g.inbox.closeAndDrain()
    3. executes remaining inboxKindDisconnect items (removes players; ignores queued gameplay/connects)
    4. g.events.Close() -> close(stoppedCh)
  App.Run -> bus.Close()

  Case D: Emergency Shutdown (Network Shutdown Timed Out / Canceled / Failed)
  ---------------------------------------------------------------------------
  App.Run -> network.Stop(netStopCtx) returns ErrShutdownIncomplete (+ ErrShutdownTimeout on deadline only) or !ShutdownStatus().Quiescent:
    1. App.Run does NOT treat Network as quiescent and logs Error (reason, unwinding, active counts)
    2. Calls game.EmergencyStop(gameStopCtx) (guaranteed >= ShutdownTimeout/2 budget):
       - enterStopping(true) -> halts drainTickBatch after in-flight item -> g.unsubscribe() -> g.inbox.closeAndDrain()
       - Discards ALL remaining active and waiting inbox items WITHOUT running disconnect drain (logs counts)
       - g.events.Close() -> close(stoppedCh)
    3. App.Run -> bus.Close() -> returns ErrIncompleteNetworkShutdown (+ ErrNetworkShutdownTimeout on deadline expiry)

  Case E: Fatal Game Condition (e.g. ErrLifecycleOverflow)
  -------------------------------------------------------
  1. Disconnect overflow in Game.enqueueLifecycle -> Game.failFatal(ErrLifecycleOverflow):
     - records fatalErr under Game.mu, calls inbox.enterFaulted(), sets faulted=true,
       closes Game.Fatal(), nudges faultedWakeCh (does NOT call requestStop or close inbox!).
  2. Game.Run wakes on <-Fatal() / <-faultedWakeCh -> halts gameplay ticks & drains
     disconnects only (drainDisconnectsOnly); new gameplay & connects return enqueueFaulted
     -> ActionRejected{RejectionServerBusy}.
  3. App.Run wakes on <-game.Fatal() -> enters the SAME coordinated shutdown sequence:
     - Network.Stop(netStopCtx) closes WS connections -> handlers publish final disconnects
     - Verified netQuiescent -> Game.Stop(gameStopCtx) finalizes inbox & drains remaining disconnects
     - bus.Close() -> App.Run returns joined error preserving ErrLifecycleOverflow.
```

---

## 6. Dependency Boundaries & Concurrency Invariants

Keep these invariants intact on every change:

1. **Strict import direction:**
   * Only `cmd/server/main.go` imports `internal/config`. Modules accept self-contained `Options` structs.
   * Only `internal/network` (plus integration tests) imports `internal/protocol`.
   * `internal/events`, `internal/network/events`, and `internal/game/events` never import `internal/network`, `internal/game`, `internal/auth`, or `internal/protocol`. `internal/events` uses stdlib only.
   * `internal/game` (including `stage` and `systems`) never imports `internal/network` (only `network/events`), `internal/auth`, or `internal/protocol`.
   * `internal/auth` never imports HTTP, WebSocket, `network`, or `game` packages.
2. **Single-writer simulation rule:** Never read or mutate `g.stages`, `Stage.ECS`, `Stage.Players`, `g.sessions`, or `g.tick` from any goroutine other than `Game.Run` (or `finalizeShutdown` after `Game.Run` exits). Every external interaction goes through `gameInbox`.
3. **Lock-ordering / no-I/O-under-lock rules:**
   * Never call `events.Bus.Publish` while holding `gameInbox.mu`, `hub.mu`, or `events.Bus.mu`.
   * Never perform WebSocket/network writes (`ws.Conn.Write`, `ws.Conn.Close`) while holding `hub.mu` or `client.mu`.
   * Never call `wg.Wait()` while holding `wsHandler.mu` (would deadlock `defer h.releaseConn()`). Instead set `h.closed = true` under `h.mu` before `quiesceOnce` spawns `wg.Wait()`.
   * Never check `stopCh` inside `gameInbox.enqueue` — `gameInbox.mu` (`enqueue` vs `closeAndDrain`) is the sole atomic shutdown barrier after `g.unsubscribe()`.
4. **Sealed intra-game subscriptions:** Register all `stage.On(...)` handlers before `Game.Start()` seals `g.events`.
5. **Protocol client/server parity:** Any change to `internal/protocol` must be reflected in [`client/src/lib/protocol/index.ts`](../client/src/lib/protocol/index.ts), [`docs/NETWORK_PROTOCOL.md`](NETWORK_PROTOCOL.md), and protocol fixture/unit tests.

---

## 7. Contributor Recipe: Adding a New Player Action

Example: adding an action like `emote.perform` (request -> validation -> gameplay system -> stage broadcast / response).

1. **Wire Contract (`internal/protocol/`, `client/src/lib/protocol/index.ts`, `docs/NETWORK_PROTOCOL.md`):**
   * Add `Action*` constant in `server/internal/protocol/actions.go`, request/response/event payload structs in the matching `server/internal/protocol/payloads_*.go` file, and any new CSNN error code in `server/internal/protocol/errors.go`.
   * Mirror constants/types in `client/src/lib/protocol/index.ts` and document them in `docs/NETWORK_PROTOCOL.md`.
2. **Domain Events (`server/internal/game/events/`):**
   * Add `<Action>Requested` struct (`SessionID uuid.UUID`, `CorrelationID string`, plus domain inputs) and outbound fact struct(s) (`*Resolved` with `CorrelationID`, or `*Broadcast` with `Recipients []uuid.UUID`).
   * If adding a new `RejectionCode`, add it to `RejectionCode` in `internal/game/events` and map it inside `mapRejectionCode` in `server/internal/network/adapter.go`.
3. **Stage Data / Components / Stage Events (`server/internal/game/stage/` — if needed):**
   * Define new `Component` types (with value receivers on `ComponentName() string`) in the matching `components_*.go` file and register JSON loaders in `loader.go` / `loader_*.go`.
   * Define intra-game domain events in `stage/events.go` and action constants in `stage/stage.go`.
4. **Gameplay System (`server/internal/game/systems/{world,combat,npc,items}/`):**
   * Implement pure gameplay logic operating on `*stage.Stage` (validating via `s.ResolveInteractable(...)`, querying/updating ECS pools, and emitting internal events onto `s.Events`).
5. **Inbox Subscription, Router & Snapshot (`server/internal/game/`):**
   * Register `events.On(g.bus, func(evt gameevents.<Action>Requested) { g.enqueueGameplay(...) })` in `Game.subscribeLocked()` in `server/internal/game/subscriptions.go`.
   * Add a `handle<Action>` method in `server/internal/game/router.go` or the matching `handler_*.go` guarded by `r.requireActiveStage(...)`, dispatching to your system, mapping domain errors via `r.rejectDomainErr(...)`, and publishing the pure outbound domain fact onto `r.bus`.
   * If tick-driven, add the system to `g.sys` in `game.New()`. If component state must be replicated to clients, extend `gameevents.EntityView`, `snapshot.go`, and `encodeEntityView` in `network/adapter.go`.
6. **Protocol Translation (`server/internal/network/adapter.go` / `adapter_*.go`):**
   * In `gameAdapter.handleInbound`, add a `case` decoding the wire payload, validating UUID/shape, and publishing `gameevents.<Action>Requested`.
   * In `gameAdapter.subscribe`, translate the outbound domain fact into `protocol.Message` and send via `hub.Send` / `hub.SendSnapshot`.
7. **Tests:**
   * Add domain & backpressure tests in `server/internal/game/` (`game_*_test.go`, zero JSON, testing via `events.Bus` + `g.step()`), wire mapping tests in `server/internal/network/` (`adapter_*_test.go` / `network_*_test.go`), end-to-end flow tests in `server/internal/app/` (`app_*_test.go`), and run `make server-check` (or `cd server && go test -race -count=1 ./...`).
