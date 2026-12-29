# Freelands Server — Guided Code Tour

This guide walks you through the Freelands Go server in the exact order things start up, connect, and process player requests.

Before reading this, skim the [Architecture Overview](../architecture/overview.md) so you recognize the major modules. Keep the code open next to this tour as you move from stop to stop.

---

## Stop 1: Entry Point, Config & Logger

Start at [`server/cmd/server/main.go`](../../server/cmd/server/main.go), alongside [`internal/config/config.go`](../../server/internal/config/config.go) and [`internal/logger/logger.go`](../../server/internal/logger/logger.go).

* **Why it exists:** Every Go executable needs one "composition root" (`main`) that reads settings and wires independent packages together.
* **What it does:**
  1. `config.Load()` loads `.env` / `server/.env`, environment variables, and CLI flags into a single `Config` struct, then runs `cfg.Validate()`.
  2. `logger.New(...)` builds a structured logger wrapping Go's standard `log/slog`.
  3. `main()` constructs the shared `events.Bus`, `auth.Service`, `character.Service` (backed by `storage.DB` when `DB_DRIVER=sqlite` or in-memory stores), `network.Network`, `game.Game`, and `app.App`. Notice that `main()` copies fields out of `cfg` into each module's own `Options` struct (`network.Options`, `game.Options`, `app.Options`, etc.) and tags module loggers with `log.WithModule("network")`.
  4. `signal.NotifyContext(...)` listens for `SIGINT` (`Ctrl+C`) or `SIGTERM` and passes that root `ctx` into `application.Run(ctx)`.
* **How it connects:** Only `main.go` imports `internal/config`. Because no internal module imports `config`, every module can be tested with tiny custom `Options` structs.
* **Understand before moving on:** Why `network.New(...)` and `game.New(...)` only *allocate* structs and do not listen on sockets or start the simulation tick yet.

---

## Stop 2: Application Lifecycle & Shutdown Coordination

Open [`server/internal/app/app.go`](../../server/internal/app/app.go) (`New` and `Run`).

* **Why it exists:** Starting and stopping concurrent servers requires strict ordering. `App` is the single coordinator that owns module startup, rollback, runtime failure reaction, and shutdown.
* **What it does:**
  * **Startup:**
    1. Calls `a.game.Start(ctx)` first so stages and game data load before players can connect (if this fails, it closes `a.bus` and returns).
    2. Launches `go a.game.Run(gameCtx)` in the background.
    3. Calls `a.network.Start(ctx)` to bind the TCP port (`net.Listen`). If binding fails, it rolls back by stopping `Network` and `Game`, cancels `gameCtx`, waits for `gameDone`, closes `bus`, and returns both errors via `errors.Join`.
    4. Launches `go a.network.Run(netCtx)` (`http.Server.Serve`).
  * **Waiting for a stop trigger:** `App.Run` blocks on a `select` over three channels:
    * `<-ctx.Done()` — normal `SIGINT`/`SIGTERM` or test cancellation.
    * `<-fatalErr` — unexpected error returned by `game.Run` or `network.Run`.
    * `<-a.game.Fatal()` — `Game` hit an unrecoverable fault (for example, `ErrLifecycleOverflow`).
  * **Coordinated shutdown (`Network` -> `Game` -> `Bus`):**
    1. **Network first (`netBudget = ShutdownTimeout / 2`):** calls `a.network.Stop(netStopCtx)`, cancels `netCtx`, and waits for `netDone`. It checks `netQuiescent := netStopErr == nil && netWaitErr == nil && a.network.IsQuiescent()`.
    2. **Game second (`gameBudget = max(ShutdownTimeout - elapsed, ShutdownTimeout - netBudget)`):**
       * If `Network` reached quiescence, calls `a.game.Stop(gameStopCtx)` (normal disconnect drain).
       * If `Network` timed out or failed, wraps `ErrIncompleteNetworkShutdown` and calls `a.game.EmergencyStop(gameStopCtx)` (discards pending inbox items without draining disconnects).
    3. **Shared bus last:** closes `a.bus.Close()` only after both modules finish, then gathers any buffered `fatalErr` or `a.game.FatalErr()` so no error is dropped if triggers raced.
* **How it connects:** `App` talks directly to `Game`, `Network`, and `events.Bus`. Neither `Network` nor `Game` shuts down the other module directly.
* **Understand before moving on:** Splitting `ShutdownTimeout` guarantees a stalled `Network` phase cannot leave `Game` with an already-expired context, and gating `Game.Stop` on `network.IsQuiescent()` prevents `Game` from closing its inbox while WebSocket handlers might still publish `SessionDisconnected`.

---

## Stop 3: The Shared Event Bus & Domain Event Contracts

Read [`server/internal/events/bus.go`](../../server/internal/events/bus.go), [`server/internal/network/events/events.go`](../../server/internal/network/events/events.go), and [`server/internal/game/events/events.go`](../../server/internal/game/events/events.go).

* **Why it exists:** `Network` needs to tell `Game` about new sessions and player inputs, and `Game` needs to tell `Network` what to send to players — without either package importing the other's implementation.
* **What it does:**
  * `events.Bus` is a pure standard-library synchronous pub/sub map keyed by Go `reflect.Type`.
  * `events.On[T](bus, fn)` registers a typed handler under `b.mu.Lock()` and returns an idempotent `sync.Once` unsubscribe closure.
  * `bus.Publish(evt)` acquires `b.mu.RLock()`, copies matching handlers into a local slice, **releases the lock**, and runs each handler synchronously on the publisher's goroutine. Running outside the lock means handlers can safely publish follow-up events or unsubscribe without deadlocking.
  * `internal/network/events` defines `SessionID` (`uuid.UUID`), `SessionConnected`, and `SessionDisconnected`.
  * `internal/game/events` defines inbound domain requests (`StageLoadedRequested`, `MoveRequested`, `ChatRequested`, `DoorOpenRequested`, `DoorCloseRequested`, `NPCTalkRequested` — each carrying an opaque `CorrelationID string`) and outbound domain facts (`StageLoadAssigned`, `StageSnapshotUpdated`, `PlayerJoinedStage`, `PlayerLeftStage`, `ChatMessageBroadcast`, `MoveResolved`, `InteractionResolved`, `ActionRejected`), plus typed `RejectionCode` and `InteractionAction` values.
* **How it connects:** Both `network` and `game` import those two tiny leaf event packages and `internal/events`. Neither leaf package imports `internal/protocol`, `internal/network`, or `internal/game`.
* **Understand before moving on:** Because `bus.Publish` releases `b.mu.RLock()` before calling handlers, an in-flight `Publish` can still enter a `Game` handler *while* `Game` is unsubscribing — which is why `gameInbox` uses its own mutex for closure (Stop 7).

---

## Stop 4: HTTP REST & Transport-Free Authentication and Characters

Read [`server/internal/auth/service.go`](../../server/internal/auth/service.go), [`server/internal/auth/store.go`](../../server/internal/auth/store.go), [`server/internal/character/character.go`](../../server/internal/character/character.go), [`server/internal/network/auth.go`](../../server/internal/network/auth.go), [`server/internal/network/character_handler.go`](../../server/internal/network/character_handler.go), and [`server/internal/network/network.go`](../../server/internal/network/network.go) (`New` and route mounting in `routes.go`).

* **Why it exists:** Players register, log in, and create/select persistent characters over HTTP REST *before* opening a WebSocket connection. Keeping `auth` and `character` free of HTTP/WebSocket code lets us swap storage backends without touching `network`.
* **What it does:**
  * `internal/network/routes.go` registers the `http.ServeMux` under `APIEndpoint` (default `/api`) for `/info`, `/health`, `/auth/register`, `/auth/login`, `/auth/logout`, `/auth/me`, `/characters`, plus `GET /ws`.
  * `auth.go` and `character_handler.go` define narrow consumer interfaces (`AuthService`, `CharacterService`). When `POST /api/auth/login` succeeds, `auth.Service` returns a `Session` with a random Base64 Bearer token and expiration time; authenticated `/api/characters` requests list or create persistent `character.Character` records for that account.
  * On `POST /api/auth/logout`, `authHandler.handleLogout` revokes the token in `auth.Service` and calls `h.hub.DisconnectAccount(identity.AccountID)` to immediately close any live WebSocket for that account.
* **How it connects:** `Network` -> `Auth` / `Character` are the only direct module-to-module calls in the server (using consumer interfaces). `Game` never calls `Auth` or `CharacterService`; it receives the selected `character.Character` snapshot on `SessionConnected`.
* **Understand before moving on:** How consumer interfaces (`network.AuthService`, `network.CharacterService`) keep `network` decoupled from concrete `storage` or in-memory store implementations.

---

## Stop 5: WebSocket Gate, Hub & Client Pumps

Read [`server/internal/network/ws_handler.go`](../../server/internal/network/ws_handler.go), [`server/internal/network/hub.go`](../../server/internal/network/hub.go), and [`server/internal/network/client.go`](../../server/internal/network/client.go).

* **Why it exists:** Each WebSocket connection is a long-lived hijacked HTTP connection that runs concurrently with other players and must authenticate quickly, enforce one session per account, drop stale snapshots for slow readers, and shut down cleanly.
* **What it does:**
  1. **Admission control (`wsHandler.trackConn`):** Rejects upgrades with `503` if shutdown started (`h.closed`) or active connections reach `MaxConnections` (default `512`). Every admitted handler increments `wg` inside `h.mu` so `beginShutdown()` can safely wait for all handlers.
  2. **5-second authentication gate (`wsHandler.authenticate`):** Reads frames until the client sends `session.handshake` with a valid Bearer `token` (validated via `h.auth.ValidateToken`) or `WSAuthTimeout` (default `5s`) closes the socket (`ErrAuthTimeout`).
  3. **Single session per account (`hub.Add`):** Registers the `client` in `hub` by `SessionID` and `AccountID`. If that account already had an open socket, `hub.Add` swaps maps under `hub.mu` and closes the older client (`ws.StatusPolicyViolation`, `"logged in from another location"`).
  4. **Lifecycle events (`wsHandler.ServeHTTP`):** If `connCtx.Err() == nil`, sends the handshake response, publishes `netevents.SessionConnected`, and registers a `defer` that calls `h.hub.Remove(c.id)` and publishes `netevents.SessionDisconnected`. Because `defer` executes LIFO and `defer h.releaseConn()` was registered first, `SessionDisconnected` finishes publishing *before* `wg.Done()` runs.
  5. **Read & write pumps (`client.run`):** Each client has a write goroutine (`writePump`) that always prioritizes `c.reliable` (responses, errors, `stage.load`, `player.joined`, `player.left`, `chat.message`) over the 1-slot `c.snapshots` channel (`sendSnapshot` overwrites older unconsumed snapshots so lag never builds a backlog). If `c.reliable` fills (`WSSendBufferSize`, default `64`), `client.send` disconnects the slow client.
  6. **Network quiescence (`Network.Stop` & `IsQuiescent`):** `Stop` calls `ws.beginShutdown()`, runs `httpServer.Shutdown` (`httpQuiesced`), waits on `ws.waitQuiescent`, detaches bus `unsubs` (`unsubbed`), and closes the listener. `IsQuiescent()` is `true` only when all three completed without timing out.
* **How it connects:** `wsHandler` publishes `SessionConnected`/`SessionDisconnected` onto `events.Bus` and forwards authenticated frames to `h.adapter.handleInbound(c.id, msg)`.
* **Understand before moving on:** `wsHandler` deliberately has a `wg.Add(1)` / `h.closed` invariant inside `h.mu`, and `wg.Wait()` runs *outside* `h.mu` so `defer h.releaseConn()` cannot deadlock.

---

## Stop 6: The Wire-to-Domain Translator

Read [`server/internal/network/adapter.go`](../../server/internal/network/adapter.go) (and `adapter_*.go`) alongside [`server/internal/protocol/protocol.go`](../../server/internal/protocol/protocol.go), [`actions.go`](../../server/internal/protocol/actions.go), [`errors.go`](../../server/internal/protocol/errors.go), and `payloads_*.go` (e.g. [`payloads_stage.go`](../../server/internal/protocol/payloads_stage.go)).

* **Why it exists:** `internal/game` should never care whether clients speak JSON, MessagePack, or Protobuf. `adapter.go` and `adapter_*.go` isolate all wire encoding and decoding inside `internal/network`.
* **What it does:**
  * **Inbound (`handleInbound`):** Rejects non-requests (`ErrInvalidMessage`), duplicate `session.handshake` frames after auth (`ErrAlreadyHandshaked`), and unknown actions (`ErrUnknownAction`) immediately on `hub.Send`. For valid gameplay actions (`stage.loaded`, `player.move`, `chat.message`, `door.open`, `door.close`, `npc.talk`), it decodes and validates payloads with `protocol.DecodePayload[T]`, parses UUIDs, and publishes pure `game/events.*Requested` events onto `a.bus`.
  * **Outbound (`subscribe`):** Registered in `network.New`. Listens for `game/events` facts (`StageLoadAssigned`, `StageSnapshotUpdated`, `PlayerJoinedStage`, `PlayerLeftStage`, `ChatMessageBroadcast`, `MoveResolved`, `InteractionResolved`, `ActionRejected`), marshals the wire `protocol.Message` **once** per broadcast, and sends it to `Recipients`:
    * `StageSnapshotUpdated{Initial: true}` uses reliable `hub.Send`; periodic tick snapshots (`Initial: false`) use latest-wins `hub.SendSnapshot`. Notice `Game` only states the domain fact (`Initial`) while `gameAdapter` owns the transport choice.
    * `InteractionResolved.Action` (`InteractionAction`) is explicitly translated by `mapInteractionAction`; any unsupported enum value logs an error and returns `ErrInternal` (`5000`) if correlated rather than leaking raw strings onto the wire.
* **How it connects:** `adapter.go` / `adapter_*.go` is the bridge between `client`/`hub` and `events.Bus` for gameplay.
* **Understand before moving on:** Wire format validation happens here in `network`; gameplay state validation happens inside `game`.

---

## Stop 7: `gameInbox`, the Tick Loop & Faulted State

Read [`server/internal/game/inbox.go`](../../server/internal/game/inbox.go), [`server/internal/game/game.go`](../../server/internal/game/game.go), and [`server/internal/game/sessions.go`](../../server/internal/game/sessions.go).

* **Why it exists:** `events.Bus` callbacks run concurrently on HTTP/WebSocket goroutines, while `Game` state (`stages`, `ECS`, `sessions`, `tick`) must only be touched by `Game.Run`. `gameInbox` is the thread-safe FIFO buffer bridging those two worlds.
* **What it does:**
  * **When `Game` subscribes:** `Game.New` allocates `inbox` but waits until `Game.Start` finishes loading data (`g.subscribeLocked()`) to attach its 8 handlers to `events.Bus`.
  * **How `gameInbox` accounts and bounds work:**
    * All events share one ordered slice (`items` / `spare` double-buffer) so causal order (e.g., connect -> move -> disconnect) is preserved.
    * `gameplayCount` and `bySession` count **queued gameplay items waiting for the next tick** (reset when `takeBatch()` swaps slices at tick start, so waiting + executing gameplay items stay `<= 2 * InboxBufferSize`). Overflow publishes `ActionRejected` (`RejectionRateLimited` for `enqueueFullSession`, `RejectionServerBusy` for `enqueueFullGlobal`) *outside* `inbox.mu` and rate-limits `Warn` logs to once per second.
    * Lifecycle events (`SessionConnected`, `SessionDisconnected`) use a separate `LifecycleInboxSize` (`1024`) bound (`maxConnects = 512`), deduplicate repeat disconnects, and coalesce same-tick unconsumed connect+disconnect pairs via tombstones and in-place compaction (`compactLocked`).
  * **4-step tick (`Game.step`):**
    1. `g.drainTickBatch()` — runs each queued item from `takeBatch()`.
    2. `g.tick++` and `tickSystems` — skips empty stages (`!s.IsActive()`) and ticks `Movement`.
    3. `g.events.Flush()` — runs tick-deferred `stage.EventBus` events (like `StageTransitionEvent`).
    4. `g.broadcastSnapshots()` — encodes `StageSnapshotUpdated{Initial: false}` for active stages.
  * **Session eviction safety (`sessions.go`):** If a player logs in twice, `sessions.add` immediately evicts the old `playerSession` and removes them from the stage. Later, when the kicked WebSocket finishes closing and sends a late `SessionDisconnected`, `removeBySession` checks `if r.byPlayer[sess.player.ID] == sess` so it never deletes the new active session.
  * **Fatal fault vs. coordinator shutdown (`game.go`):** If a distinct `SessionDisconnected` overflows `LifecycleInboxSize` (`failFatal(ErrLifecycleOverflow)`), `Game` enters faulted mode (`inbox.enterFaulted()`, closes `Game.Fatal()`, nudges `faultedWakeCh`) **without closing `inbox`**. Gameplay and connects reject with `enqueueFaulted`, simulation ticks halt, and `Game.Run` drains disconnects only (`drainDisconnectsOnly`) until `App` finishes `Network.Stop` and calls `Game.Stop` (drains final disconnects only) or `Game.EmergencyStop` (discards pending items). Both share `finalizeOnce` for idempotency.
* **Understand before moving on:** Acceptance into `gameInbox` happens before `closeAndDrain()`, meaning no concurrent `enqueue` can be stranded after shutdown; however, queued *gameplay* items are intentionally skipped if `Game` enters faulted mode or shuts down before the next tick runs.

---

## Stop 8: Action Routing, Stages, Systems & World Data

Read [`server/internal/game/router.go`](../../server/internal/game/router.go) (and `handler_*.go`), [`server/internal/game/snapshot.go`](../../server/internal/game/snapshot.go), [`server/internal/game/ecs/ecs.go`](../../server/internal/game/ecs/ecs.go), [`server/internal/game/spatial/`](../../server/internal/game/spatial/), [`server/internal/game/stage/stage.go`](../../server/internal/game/stage/stage.go), [`event_bus.go`](../../server/internal/game/stage/event_bus.go), [`loader.go`](../../server/internal/game/stage/loader.go) (`loader_*.go`), and [`server/internal/game/systems/`](../../server/internal/game/systems/) (`world`, `combat`, `npc`, `items`). Also peek at [`data/archetypes.json`](../../data/archetypes.json) and [`data/stages/town_square.json`](../../data/stages/town_square.json).

* **Why it exists:** Splits transport routing (`router.go` / `handler_*.go`), ECS storage (`game/ecs/`), spatial geometry (`game/spatial/`), world data (`stage/`), client visibility projection (`snapshot.go`), and actual game rules (`systems/{world,combat,npc,items}/`).
* **What it does:**
  * **World loading (`stage.LoadCatalog`):** Reads `data/archetypes.json` and `data/stages/*.json` with strict `DisallowUnknownFields()` JSON parsing, builds each `stage.Stage`, spawns static entities (NPCs, doors, spawn points), and validates parent hierarchies.
  * **Character vs. Player vs. ECS Entity:** `character.Character` holds persistent account-owned character data; the ECS `Entity` (`ecs.EntityID`) is that character's ephemeral in-world runtime representation inside a single `Stage`; and `stage.Player` is the glue binding persistent `Character` data to its live ECS `EntityID` (cleared by `RemovePlayer` on disconnect or portal transition and regenerated by `AddPlayer` in the next stage).
  * **Stage-per-world ECS (`game/ecs/ecs.go`, `stage/stage.go`):** Each `Stage` owns an isolated `ecs.Store` holding entity IDs (`uuid.UUID`) and typed `componentPool[T]` maps (`Transform`, `IdentityComponent`, `MovementComponent`, `InteractableComponent`, `DoorComponent`, `LockComponent`, `PortalComponent`, `DialogueComponent`, `HealthComponent`, `HierarchyComponent`, defined in `components_*.go`). `Query` with `With`/`Without` iterates matching entities using generic helpers (`ecs.Get`, `ecs.Set`).
  * **Action routing (`router.go` / `handler_*.go`):** Checks session existence and `sessionStateStageLoaded` via `requireActiveStage` (so actions before `stage.loaded` fail with `RejectionInvalidStageState`), invokes systems (`world`, `combat`, `npc`, `items`), translates domain errors (`ErrOutOfRange`, `ErrCannotMove`, `ErrNotInteractable`, `ErrEntityNotFound`) via `rejectDomainErr`, and handles soft gameplay failures like `*stage.DoorLockedError` (`InteractionResolved{Success: false, Message: ...}`).
  * **Snapshotting (`snapshot.go`):** `buildStageEntities` queries `IdentityComponent` + `Transform` and copies only client-safe fields into `gameevents.EntityView` (transform, `InteractableView`, `DoorView`), keeping server-only state (`LockComponent`, `PortalComponent`, `DialogueComponent`) off the wire.
* **Understand before moving on:** `stage.EventBus` is completely separate from `internal/events.Bus`: subscribers are registered before `Start()` calls `g.events.Seal()`, and emitted events buffer until `g.events.Flush()` runs at step 3 of `Game.step`.

---

## Stop 9: Tracing Two Player Requests End-to-End

Now follow everything together along two real paths:

### Trace A: Player Move (`player.move`)
1. Browser sends WebSocket JSON `{"type":"request","action":"player.move","request_id":"mv-1","payload":{"x":25,"z":20}}`.
2. `client.readPump` (`network/client.go`) reads text frame, calls `protocol.Decode`, checks validity, and passes `msg` to `gameAdapter.handleInbound`.
3. `gameAdapter.handleInbound` (`network/adapter.go` / `adapter_stage.go`) decodes `MoveRequestPayload` (validates `X`/`Z` are present and finite) and calls `a.bus.Publish(gameevents.MoveRequested{SessionID, CorrelationID: "mv-1", X: 25, Z: 20})`.
4. `events.Bus.Publish` (`events/bus.go`) snapshots `Game`'s `MoveRequested` handler and runs `g.enqueueGameplay(...)` (`game/game.go`), which acquires `gameInbox.mu` (`inbox.go`) and pushes the task into `q.items` (or rejects with `RejectionRateLimited`/`RejectionServerBusy`/`RejectionServerBusy` while shutting down).
5. On the next `20 Hz` tick, `Game.step(dt)` swaps the batch via `g.drainTickBatch()` and runs `g.router.handleMove(evt)` (`game/handler_stage.go`).
6. `router.handleMove` verifies `sess.state == sessionStateStageLoaded`, calls `movementSys.Move(s, entityID, 25, 20)` (`systems/world/movement.go`) to clamp coordinates to stage bounds and set `mc.Path = []Vec3{dest}`, and emits `stage.MovementStartedEvent` on `s.Events`.
7. `router.handleMove` calls `r.bus.Publish(gameevents.MoveResolved{SessionID, CorrelationID: "mv-1", Success: true})`.
8. Synchronously inside that `Publish`, `gameAdapter`'s `MoveResolved` listener builds a `protocol.MsgResponse` echoing `RequestID: "mv-1"` and calls `a.hub.Send(sid, msg)`, pushing it onto `client.reliable` -> `client.writePump` sends it to the browser.
9. Over subsequent ticks, step 2 of `Game.step` (`world.Movement.Tick`) moves `tr.Position` along `mc.Path`, and step 4 (`broadcastSnapshots`) publishes `StageSnapshotUpdated{Initial: false}` -> `gameAdapter` marshals it once and pushes to each player's 1-slot `client.snapshots`.

### Trace B: Cross-Stage Portal Transition (`door.open`)
1. `door.open` follows the same inbound path through `gameAdapter` -> `gameInbox` -> `router.handleDoorOpen` (`game/handler_stage.go`).
2. `world.Door.Open` (`systems/world/door.go`) verifies range & interactable action (`s.ResolveInteractable`), sees a `PortalComponent` with a non-nil `TargetStageID`, and queues `s.Events.Emit(stage.StageTransitionEvent{...})` onto `stage.EventBus`, returning `nil`.
3. `router.handleDoorOpen` publishes `gameevents.InteractionResolved{Action: gameevents.InteractionDoorOpen, Success: true}` back to the requester.
4. At step 3 of `Game.step`, `g.events.Flush()` delivers `StageTransitionEvent` to `Game.handleStageTransition` (`game/game.go`), which removes the player from `FromStage`, notifies remaining players on `FromStage` (`PlayerLeftStage` -> `player.left`), switches the session back to `sessionStateStageLoading` (`pendingStageID = destStage.ID`), and publishes `StageLoadAssigned` (`stage.load`).
5. Once the browser loads the new stage and sends `stage.loaded`, `router.handleStageLoaded` spawns the player in the destination stage, sends `StageSnapshotUpdated{Initial: true}` reliably, and notifies others there via `PlayerJoinedStage`.

---

## Stop 10: Reading & Running the Test Suite

To see every guarantee proven in code, inspect these test files:

* [`server/internal/arch_test.go`](../../server/internal/arch_test.go) — automated import-boundary guard across all production Go packages.
* [`server/internal/protocol/protocol_test.go`](../../server/internal/protocol/protocol_test.go) — wire envelope/payload edge cases plus `docs/protocol-fixtures/{valid,invalid}.json` verification.
* [`server/internal/game/stage/data_integrity_test.go`](../../server/internal/game/stage/data_integrity_test.go) — cross-validates `data/` catalogs, spawn points, POIs, patrol routes, and NPC spawns.
* [`server/internal/events/bus_test.go`](../../server/internal/events/bus_test.go) — fan-out, idempotent unsubscribe, nested publish, close behavior, concurrency.
* [`server/internal/game/inbox_test.go`](../../server/internal/game/inbox_test.go) — FIFO order, per-session & global caps, connect/disconnect lifecycle bounds, coalescing/dedup, faulted state rejection, `closeAndDrain` races.
* `server/internal/game/game_*_test.go` (e.g. [`game_movement_test.go`](../../server/internal/game/game_movement_test.go), [`game_lifecycle_test.go`](../../server/internal/game/game_lifecycle_test.go), [`game_combat_test.go`](../../server/internal/game/game_combat_test.go)) — stage loading, movement, portals, locked doors, NPC dialogue, kick-old eviction, `Faulted` disconnect draining, `EmergencyStop`, `Stop` timeout.
* `server/internal/network/adapter_*_test.go` & `network_*_test.go` (e.g. [`network_http_test.go`](../../server/internal/network/network_http_test.go), [`network_ws_test.go`](../../server/internal/network/network_ws_test.go), [`network_shutdown_test.go`](../../server/internal/network/network_shutdown_test.go)) — REST auth, 5s WS timeout, duplicate handshake rejection, `MaxConnections`, `InteractionAction` mapping, `Initial` snapshot routing, `IsQuiescent()` HTTP & WS timeout recovery.
* `server/internal/app/app_*_test.go` ([`app_lifecycle_test.go`](../../server/internal/app/app_lifecycle_test.go), [`app_shutdown_test.go`](../../server/internal/app/app_shutdown_test.go)) — end-to-end startup failure rollback, auth -> handshake -> stage load -> move -> chat over `events.Bus`, `Network -> Game -> Bus` shutdown ordering, `EmergencyStop` on Network timeout, and `Game.Fatal()` coordinated shutdown.

Run all server checks from the repo root with `make server-check`, or directly from `server/`:

```bash
cd server
go test -race -count=1 ./...
go vet ./...
```

---

## Where to Go Next

* [Go Concepts Used in Freelands](go-concepts.md) — deeper explanation of the Go features seen in this tour.
* [Package Responsibilities](../architecture/package-responsibilities.md) — quick guide to where new features belong.
* [Execution Flows](../architecture/flows.md) — Mermaid sequence diagrams for startup, shutdown, connections, and requests.
* [Architecture Decision Records](../decisions/) — reasoning and trade-offs behind the main boundaries.
* [Contributing Guide](../../CONTRIBUTING.md) — setup, checks, and workflow.
