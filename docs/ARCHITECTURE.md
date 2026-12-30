# Freelands — Architecture Reference

Comprehensive engineering reference for the Freelands Go game server ([`server/`](../server/)) and SvelteKit 5 / Three.js web client ([`client/`](../client/)).

* **Wire specification:** [NETWORK_PROTOCOL.md](NETWORK_PROTOCOL.md) (verified against [`docs/protocol-fixtures/`](protocol-fixtures/valid.json))
* **Setup, config & controls:** [README.md](../README.md)
* **Contributing, lookup table & feature recipe:** [CONTRIBUTING.md](../CONTRIBUTING.md)
* **Game design:** [GDD.md](GDD.md)

---

## 1. System Overview & Module Topology

Freelands uses an **authoritative server** model. The browser client sends player *requests* (`player.move`, `door.open`, `target.attack`, `technique.use`, etc.). The Go server validates every rule, mutates world state on a single simulation goroutine, persists character data via SQL, and broadcasts resolved facts and snapshots back to connected clients.

```mermaid
flowchart TD
    %% Composition root & app
    Main["cmd/server/main.go\n(Sole consumer of config)"] --> Config["internal/config"]
    Main --> Logger["internal/logger"]
    Main --> App["internal/app (App.Run)"]
    Main --> Storage["internal/storage\n(SQLite / migrations)"]

    App --> Network["internal/network\n(HTTP, WS, hub, client, adapter*.go)"]
    App --> Game["internal/game\n(Tick loop, gameInbox, handler_*.go)"]
    App --> Bus["internal/events\n(stdlib synchronous Bus)"]

    %% Auth & character RPCs
    Network -->|"AuthService / CharacterService"| Auth["internal/auth"]
    Network --> Character["internal/character"]
    Auth --> Storage
    Character --> Storage
    Network -->|"Sole wire JSON codec"| Protocol["internal/protocol\n(payloads_*.go)"]

    %% Cross-module events
    Network <-->|"Session & gameplay events"| Bus
    Game <-->|"Session & gameplay events"| Bus
    Network -.->|"Owns"| NetEvents["internal/network/events"]
    Game -.->|"Owns"| GameEvents["internal/game/events"]

    %% Game internal layering (strictly acyclic, downward)
    Game --> Stage["internal/game/stage\n(Stage, components_*.go, loader*.go)"]
    Game --> SysWorld["internal/game/systems/world\n(movement, door, respawn)"]
    Game --> SysCombat["internal/game/systems/combat\n(attack, damage, technique, weapon, regen, ai)"]
    Game --> SysNPC["internal/game/systems/npc\n(npc_ai, dialogue, quest, merchant)"]
    Game --> SysItems["internal/game/systems/items\n(loot, pickup, consumable)"]

    SysNPC --> SysWorld
    SysWorld --> Stage
    SysCombat --> Stage
    SysNPC --> Stage
    SysItems --> Stage

    Stage --> ECS["internal/game/ecs\n(EntityID, Store, Query)"]
    Stage --> Spatial["internal/game/spatial\n(Vec3, Bounds, Collision, Traversal, NavGrid)"]
    Spatial --> ECS
    Stage --> Leaf["Domain Leaf Catalogs\n(character, item, dialogue, quest, progression)"]
    Data["data/\n(archetypes, items, shops, dialogues,\nquests, stages, techniques)"] -->|"Loaded at Game.Start"| Stage

    %% Client
    Client["client/ (SvelteKit 5 + Three.js)"] <-->|"REST + WebSocket JSON"| Network
```

### Package Ownership & Dependency Rules

Every production import boundary below is enforced automatically by [`server/internal/arch_test.go`](../server/internal/arch_test.go) (`make server-test-arch`).

| Package | Owns | Forbidden Imports |
|---|---|---|
| [`cmd/server`](../server/cmd/server/main.go) | Composition root, build `Version`, OS signal handling, `storage.Open` / `defer db.Close` | — |
| [`internal/config`](../server/internal/config/config.go) | `.env` / env / CLI flags (`Config.Validate`); production safety checks | Imported **only** by `cmd/server` |
| [`internal/app`](../server/internal/app/app.go) | Startup (`Game` → `Network`), rollback, fatal-error reaction, ordered teardown (`Network` → `Game` → `Bus`) | `internal/config` |
| [`internal/logger`](../server/internal/logger/logger.go) | Structured `slog` wrapper with typed fields and `WithModule`, injected via `Options` | `game`, `network`, `protocol`, `storage`, `config` |
| [`internal/events`](../server/internal/events/bus.go) | Pure stdlib synchronous pub/sub `Bus` (`On[T]`, `Publish`, `Close`) | Any other `internal/*` package |
| [`internal/auth`](../server/internal/auth/service.go) | Account registration, `BcryptHasher`, Bearer session token store interfaces | `game`, `network`, `protocol`, `storage`, `config` |
| [`internal/character`](../server/internal/character/character.go) | Persistent `Character` records, attribute rules, `ItemRecord` / `Repository` / `Service` | `game`, `network`, `protocol`, `storage`, `config` |
| [`internal/item`](../server/internal/item/item.go) | Static item & merchant catalogs, `ItemID` UUIDs, JSON loaders | `game`, `network`, `protocol`, `storage`, `config` |
| [`internal/dialogue`](../server/internal/dialogue/dialogue.go) | Dialogue trees, entry rules, conditions (`QuestEvaluator`), JSON loader | `game`, `network`, `protocol`, `storage`, `config` |
| [`internal/quest`](../server/internal/quest/quest.go) | Quest definitions, objective types, rewards, status rules, JSON loader | `game`, `network`, `protocol`, `storage`, `config` |
| [`internal/progression`](../server/internal/progression/catalog.go) | 9-discipline closed ring, 9 seams, `uint16` `0–999` proficiency, strata, mastery, technique catalog | `game`, `network`, `protocol`, `storage`, `config` |
| [`internal/storage`](../server/internal/storage/db.go) | Portable ANSI SQL stores (`Account`, `Token`, `Character`, `Item`, `Progression`, `Quest`), checksum-verified embedded migrations, `sqlite` dialect | Not imported by `game`, `network`, or leaf packages |
| [`internal/protocol`](../server/internal/protocol/protocol.go) | Wire envelope, `Action*` constants, CSNN `ErrorCode`s, `payloads_*.go`, `DecodePayload` / `Validate` | Any other `internal/*` package |
| [`internal/network`](../server/internal/network/network.go) | HTTP server (`routes.go`, `lifecycle.go`), REST handlers, WS gate (`ws_handler.go`), `hub`, `client`, stage GLB asset serving, protocol codec (`adapter.go`, `adapter_*.go`) | `internal/game` (except `game/events`), `stage`, `systems`, `ecs`, `spatial`, `storage`, `config` |
| [`internal/network/events`](../server/internal/network/events/events.go) | `SessionID`, `SessionConnected` (with `character.Character`), `SessionDisconnected` | Only `internal/auth`, `internal/character` allowed |
| [`internal/game`](../server/internal/game/game.go) | Simulation loop (`runtime.go`), `gameInbox`, `sessionRegistry`, `router.go` + `handler_*.go`, `subscriptions.go`, `tick_sync.go`, `snapshot.go` | `internal/network` (except `network/events`), `protocol`, `auth`, `storage`, `config` |
| [`internal/game/events`](../server/internal/game/events/events.go) | Pure gameplay requests (`*Requested`) & facts (`*Resolved`, `*Broadcast`, `EntityView`, `RejectionCode`, `InteractionAction`) | Any other `internal/*` package |
| [`internal/game/ecs`](../server/internal/game/ecs/ecs.go) | Pure generic single-threaded `EntityID`, `Component`, `Store`, typed pools, `Query` | Any other `internal/*` package |
| [`internal/game/spatial`](../server/internal/game/spatial/bounds.go) | Right-handed Y-up math (`Vec3`, `Quat`, `Transform`), `Bounds`, `CollisionWorld`, `TraversalWorld`, `NavGrid` | Only `internal/game/ecs` allowed |
| [`internal/game/stage`](../server/internal/game/stage/stage.go) | `Stage` runtime, `stage.Player`, `components_*.go`, `inventory.go`, `equipment.go`, `ai_world.go`, `loader*.go`, tick-deferred `stage.EventBus` | `systems`, `game/events`, `network`, `protocol`, `config` |
| [`internal/game/systems/world`](../server/internal/game/systems/world/movement.go) | Path-following `Movement`, `Door`, `Respawn` | `combat`, `npc`, `items`, `network`, `protocol`, `config` |
| [`internal/game/systems/combat`](../server/internal/game/systems/combat/attack.go) | `Attack`, `Damage`, `Technique`, `weapon.go`, `ResourceRegen`, creature `AI` | `world`, `npc`, `items`, `network`, `protocol`, `config` |
| [`internal/game/systems/items`](../server/internal/game/systems/items/loot.go) | `Loot`, `Pickup`, `Consumable` | `world`, `combat`, `npc`, `network`, `protocol`, `config` |
| [`internal/game/systems/npc`](../server/internal/game/systems/npc/npc_ai.go) | `NPCRoutine`, `Dialogue`, `Quest`, `Merchant` | May import `systems/world` only among sibling systems; forbids `combat`, `items`, `network`, `protocol`, `config` |

---

## 2. Codebase Organization & Uniform Feature Naming

Across boundary layers, every gameplay feature uses the same domain suffix so finding every file for a feature takes one glance:

| Domain | `protocol/` | `game/events/` | `network/` | `game/` | `systems/` | `stage/` |
|---|---|---|---|---|---|---|
| Stage / World | `payloads_stage.go` | `stage.go` | `adapter_stage.go` | `handler_stage.go` | `world/` | `stage.go`, `components_world.go` |
| Combat | `payloads_combat.go` | `combat.go` | `adapter_combat.go` | `handler_combat.go` | `combat/` | `components_combat.go` |
| Dialogue | `payloads_dialogue.go` | `dialogue.go` | `adapter_dialogue.go` | `handler_dialogue.go` | `npc/dialogue.go` | `components_world.go` |
| Inventory / Items | `payloads_inventory.go` | `inventory.go` | `adapter_inventory.go` | `handler_inventory.go` | `items/` | `components_items.go`, `inventory.go`, `equipment.go` |
| Merchant | `payloads_merchant.go` | `merchant.go` | `adapter_merchant.go` | `handler_merchant.go` | `npc/merchant.go` | `components_world.go` |
| Progression | `payloads_progression.go` | `progression.go` | `adapter_progression.go` | `handler_progression.go` | `combat/technique.go`, `combat/resource_regen.go` | `components_progression.go` |
| Quest | `payloads_quest.go` | `quest.go` | `adapter_quest.go` | `handler_quest.go` | `npc/quest.go` | `components_progression.go` |

### Structural Conventions & File-Size Guardrails

* **`Game` struct grouping ([`game.go`](../server/internal/game/game.go)):** Flat fields are grouped into four named sub-structs: `catalogs` (`gameCatalogs`), `stores` (`gameStores`), `sys` (`gameSystems`), and `rt` (`gameRuntime`).
* **Domain handler isolation ([`router_context.go`](../server/internal/game/router_context.go)):** Each `handler_*.go` struct depends only on the slim shared `*routerContext` plus the specific systems/stores it calls — never on `*Game`.
* **Direct package ownership:** Callers import `ecs.Store` and `spatial.Vec3` directly without re-export alias shims in `stage/`.
* **File-size targets:** `150–350 LoC` target per non-test Go file, `400 LoC` soft cap, `>500 LoC` review trigger to split. Test files split along the same domain boundaries (`game_*_test.go`, `adapter_*_test.go`, `network_*_test.go`, `app_*_test.go`).

---

## 3. Identity & Data Ownership Model

Freelands separates persistent character identity from live world entities:

* **`Character` ([`internal/character`](../server/internal/character/character.go)):** Persistent, account-owned domain record (`CharacterID`, `OwnerID`, `Name`, attributes, respecialization cooldown) stored in SQL/memory and managed over `/api/characters`.
* **ECS `Entity` (`ecs.EntityID` in `Stage.ECS`):** Ephemeral runtime representation inside a single `Stage` (transform, movement, health, etc.). Generated fresh on `Stage.AddPlayer` (`uuid.New()`), distinct from `CharacterID`, and destroyed on `Stage.RemovePlayer`.
* **`Player` (`stage.Player`):** Runtime glue binding persistent `character.Character` data to its live `ecs.EntityID`. `playerSession` retains `*stage.Player` across stage transitions while `EntityID` resets to `uuid.Nil` on exit and regenerates on entering the destination stage.

### Single-Owner Mutable State Table

| Data | Single Owner | How Other Code Interacts |
|---|---|---|
| Accounts & Bearer session tokens | `auth.Service` + `storage.DB` (or memory store) | Narrow `network.AuthService` interface; SQLite runs WAL mode with `MaxOpenConns(1)` |
| Persistent characters, items, quests, progression | `character.Service` + `storage.DB` | REST handlers & WS handshake checks; value snapshots passed to `Game` on `SessionConnected` |
| HTTP server & WebSocket sockets | `network.Network`, `hub`, `wsHandler`, `client` | `client` goroutines own socket I/O; `hub.mu` guards active connection maps |
| Pending cross-goroutine simulation events | `gameInbox` ([`inbox.go`](../server/internal/game/inbox.go)) | Producers call `enqueue` from `events.Bus` callbacks; `Game.Run` swaps batches under `inbox.mu` |
| Stages, ECS stores, sessions, tick counter | `game.Game` | Mutated **only** on `Game.Run` (and shutdown finalizer after `Run` exits); zero locks inside ECS/systems |
| World definitions on disk | [`data/`](../data/stages/) | Read once at `Game.Start()` with strict unknown-field rejection and cross-validation (`TestDataIntegrity`) |

---

## 4. Two-Scope Event Model & Protocol Boundary

### A. App-Scoped Synchronous Bus ([`internal/events/bus.go`](../server/internal/events/bus.go))

* Pure stdlib pub/sub keyed by concrete Go event type (`reflect.TypeFor[T]()`).
* `events.On[T](bus, fn)` registers a typed handler under `b.mu.Lock()` and returns an idempotent `sync.Once` unsubscribe closure.
* `bus.Publish(evt)` snapshots matching handlers under `b.mu.RLock()`, **releases the lock**, and invokes handlers synchronously on the caller's goroutine.
  * Nested `Publish` and self-unsubscribe cannot deadlock.
  * An in-flight `Publish` can still invoke a snapshotted handler concurrently with `unsubscribe()`, which is why `Game` serializes `enqueue` vs `closeAndDrain` under `gameInbox.mu`.

### B. Domain-Owned Contracts & Wire Adapter (`network/adapter.go`, `adapter_*.go`)

* [`internal/network/events/events.go`](../server/internal/network/events/events.go): owns `SessionID = uuid.UUID`, `SessionConnected` (carrying `AccountID` and `character.Character`), and `SessionDisconnected`.
* [`internal/game/events/`](../server/internal/game/events/events.go): owns all gameplay requests (`*Requested`, carrying opaque `CorrelationID string`) and facts (`*Resolved`, `*Broadcast` with `Recipients []uuid.UUID`, `StageSnapshotUpdated`, `ActionRejected`), plus typed `InteractionAction` and `RejectionCode`.
* [`internal/network/adapter.go`](../server/internal/network/adapter.go) (and `adapter_*.go`): the **sole** boundary translating between `internal/protocol` wire JSON and `internal/game/events`.
  * **Inbound:** validates `MsgRequest`, rejects duplicate `session.handshake` (`ErrAlreadyHandshaked = 2002`) and unknown actions (`ErrUnknownAction = 1201`), decodes via `protocol.DecodePayload[T]`, parses UUIDs, and publishes `gameevents.*Requested`.
  * **Outbound:** marshals each `protocol.Message` **once** per broadcast before fanning out to `Recipients`. `StageSnapshotUpdated{Initial: true}` uses reliable `hub.Send`; periodic snapshots (`Initial: false`) use droppable 1-slot `hub.SendSnapshot`. `InteractionAction` maps explicitly via `mapInteractionAction` (unsupported values log an error and return `ErrInternal = 5000` if correlated).

### C. Game-Scoped Deferred Bus ([`internal/game/stage/event_bus.go`](../server/internal/game/stage/event_bus.go))

* Owned exclusively by `Game` (`g.events`) and shared across stages via `s.Events = g.events`.
* Subscribers register before `Game.Start()` calls `g.events.Seal()`.
* Systems emit domain facts (`MovementStartedEvent`, `DoorOpenedEvent`, `DoorClosedEvent`, `DoorLockedEvent`, `NPCSpokeEvent`, `StageTransitionEvent`, etc.) queued until step 3 of `Game.step(dt)` (`g.events.Flush()`), processed in waves (capped at `maxFlushWaves = 64` to fail fast on accidental cycles).

---

## 5. Concurrency, Lock Ownership & `gameInbox`

### Goroutine & Lock Ownership Map

```text
Goroutine Class                 Owns / Executes                       Locks Acquired (Order)
------------------------------------------------------------------------------------------------
HTTP/REST Handlers (net/http)   authHandler / characterHandler        auth/char stores -> hub.mu
                                                                      [never holds hub.mu across I/O]

WS Conn Goroutine (1/conn)      wsHandler.ServeHTTP                   wsHandler.mu (trackConn)
                                  -> authenticate (5s timer)          hub.mu (Add / Remove)
                                  -> client.readPump                  events.Bus.mu (RLock -> release)
                                  -> adapter.handleInbound            gameInbox.mu (enqueue)

WS Write Goroutine (1/conn)     client.writePump                      ctx / channel select only
                                  -> priority: reliable > snapshots   client.conn.Write (writeTimeout)

Game Simulation Goroutine (1)   Game.Run -> step(dt)                  Game.mu (lifecycle transitions)
                                  EXCLUSIVE unsynchronized owner of:  gameInbox.mu (takeBatch / release)
                                  stages, sessions, router, tick,     stage.EventBus.mu (Flush pop)
                                  ECS Stores                          events.Bus.mu (RLock -> release)
```

### Bounded Atomic `gameInbox` ([`server/internal/game/inbox.go`](../server/internal/game/inbox.go))

All asynchronous events for `Game` enter a single mutex-protected, double-buffered FIFO slice (`items` / `spare`):

* **Causal FIFO ordering:** Connect, gameplay, and disconnect events share one ordered slice so arrival order (`SessionConnected` → `StageLoadedRequested` → `MoveRequested` → `SessionDisconnected`) is preserved.
* **Gameplay backpressure:** `gameplayCount` and `bySession` count **queued items waiting for the next tick** (reset on `takeBatch()`, so waiting + executing stays `<= 2 * InboxBufferSize`). Defaults: `MaxSessionInboxSize = 16` per session (`RejectionRateLimited` → `1301`), `InboxBufferSize = 256` global (`RejectionServerBusy` → `5001`). Overflow never blocks WS reader goroutines, never publishes while holding `inbox.mu`, and rate-limits `Warn` logs to once per second.
* **Lifecycle budget, dedup & coalescing:** `Network.Options.MaxConnections` defaults to `512` (HTTP `503` when full). `gameInbox` reserves `LifecycleInboxSize = 1024` (`maxConnects = 512`), deduplicates repeat disconnects, and coalesces unconsumed same-tick connect+disconnect pairs via tombstones + in-place compaction (`compactLocked`).
* **Faulted / stopping / emergency modes:**
  * `SessionConnected` overflow → `enqueueFullLifecycle`, emits `ActionRejected{RejectionServerBusy}`.
  * `SessionDisconnected` overflow → fail-closed `failFatal(ErrLifecycleOverflow)`: calls `inbox.enterFaulted()` (purges queued non-disconnects to reclaim full `LifecycleInboxSize` for disconnects, rejects new gameplay/connects with `enqueueFaulted`, halts ticks), closes `Game.Fatal()`, and runs `drainDisconnectsOnly()` until `App` stops `Network`.
  * Graceful `Game.Stop` → `enterStopping(false)` (purges queued non-disconnects, admits late disconnects until `closeAndDrain()`, skips remaining active-batch non-disconnects after the in-flight item finishes).
  * `Game.EmergencyStop` → `enterStopping(true)` (monotonically rejects all new admissions, halts after the in-flight item, discards all remaining items and logs `discardedDisconnects`).
  * Post-closure admissions return `enqueueClosed` without publishing onto a closing bus.

### Simulation Tick Pipeline (`Game.step(dt)` at `GAME_TICK_RATE_HZ`, default `20 Hz`)

1. **`drainTickBatch()`** — swaps double-buffered FIFO slice via `takeBatch()`, skips tombstones, runs `SessionConnected`, gameplay `handler_*.go`, and `SessionDisconnected` items, then `clear(batch)` on release.
2. **Tick systems** — increments `g.tick`, skips inactive stages (`len(s.Players) == 0`), and advances movement, combat/AI, resource regen, NPC routines, and respawns.
3. **`g.events.Flush()`** — delivers deferred `stage.EventBus` events (such as `StageTransitionEvent`).
4. **`broadcastSnapshots()`** — projects client-safe `EntityView`s (`snapshot.go`, keeping `LockComponent`, `PortalComponent`, and `DialogueComponent` server-only) and publishes `StageSnapshotUpdated{Initial: false}`.

### Hard Concurrency & Boundary Invariants

1. **Import direction:** Enforced by [`arch_test.go`](../server/internal/arch_test.go) — only `cmd/server` imports `config`; only `network` (+ tests) imports `protocol`; `game` never imports `network` (only `network/events`) or `protocol`.
2. **Single-writer simulation:** Never read or mutate `stages`, `Stage.ECS`, `Stage.Players`, `sessions`, or `tick` outside `Game.Run` (or shutdown finalization after `Run` exits).
3. **No I/O or publish under locks:** Never call `events.Bus.Publish` while holding `gameInbox.mu`, `hub.mu`, or `events.Bus.mu`. Never call WS `Write`/`Close` while holding `hub.mu` or `client.mu`. Never call `wg.Wait()` while holding `wsHandler.mu`. Never check `stopCh` inside `gameInbox.enqueue` (`gameInbox.mu` is the sole atomic shutdown barrier after `unsubscribe()`).
4. **Sealed intra-game bus:** Register all `stage.On(...)` handlers before `Game.Start()` calls `g.events.Seal()`.
5. **Protocol parity:** Mirror every `internal/protocol` change in [`client/src/lib/protocol/index.ts`](../client/src/lib/protocol/index.ts), [NETWORK_PROTOCOL.md](NETWORK_PROTOCOL.md), and [`docs/protocol-fixtures/`](protocol-fixtures/valid.json).

---

## 6. Core Runtime Flows

### 6.1 Application Startup & Failure Rollback

[`App.Run(ctx)`](../server/internal/app/app.go) starts `Game` before `Network` so world catalogs are loaded and bus handlers subscribed before any client can connect.

```mermaid
sequenceDiagram
    participant Main as main.go
    participant App as App.Run
    participant Game as game.Game
    participant Net as network.Network
    participant Bus as events.Bus

    Main->>App: Run(ctx)
    App->>Game: Start(ctx)
    Note over Game: Load data/ catalogs, Seal stage.EventBus,<br/>subscribeLocked() on events.Bus
    alt Game.Start fails
        App->>Bus: Close()
        App-->>Main: return start error
    else Game.Start succeeds
        App->>Game: go Run(gameCtx)
        App->>Net: Start(ctx)
        Note over Net: net.Listen TCP + signal Ready()
        alt Network.Start fails (rollback)
            App->>Net: Stop(rollbackCtx)
            App->>Game: Stop(rollbackCtx)
            App->>App: cancelGame(), wait gameDone
            App->>Bus: Close()
            App-->>Main: return joined errors
        else Network.Start succeeds
            App->>Net: go Run(netCtx) (httpServer.Serve)
            Note over App: Wait on ctx.Done(), fatalErr, or game.Fatal()
        end
    end
```

### 6.2 Coordinated Shutdown (`Network` → `Game` → `Bus`)

`ShutdownTimeout` is split so `Network` gets half (`netBudget = ShutdownTimeout / 2`) and `Game` gets at least the remaining half (`max(ShutdownTimeout - elapsed, ShutdownTimeout - netBudget)`). `Network.IsQuiescent()` / `ShutdownStatus()` requires WS handler drain (`wsHandler.wg`), clean `httpServer.Shutdown` + HTTP request WaitGroup drain (`httpWG`), listener closure, and bus unsubscription.

```mermaid
sequenceDiagram
    participant Trigger as ctx.Done() / fatalErr / game.Fatal()
    participant App as App.Run
    participant Net as Network + wsHandler
    participant Game as Game + gameInbox
    participant Bus as events.Bus

    Trigger->>App: Wake select loop
    Note over Game: If game.Fatal() closed:<br/>enterFaulted(), halt ticks, drainDisconnectsOnly()

    App->>Net: Stop(netStopCtx)
    Net->>Net: state=stopped, reject new HTTP/WS (503), CloseAll
    Net->>Net: httpServer.Shutdown + waitQuiescent (WS & HTTP WGs)
    Net->>Bus: unsub gameAdapter
    Net-->>App: ShutdownStatus (Quiescent=true or ErrShutdownIncomplete)

    alt netStatus.Quiescent == true && Stop == nil
        App->>Game: Stop(gameStopCtx) (enterStopping(false))
        Game->>Bus: unsubscribe()
        Game->>Game: inbox.closeAndDrain() -> execute Disconnects ONLY
        Game->>Game: events.Close(), close(stoppedCh)
    else Network timed out, canceled, failed, or still unwinding
        App->>Game: EmergencyStop(gameStopCtx) (enterStopping(true))
        Game->>Bus: unsubscribe()
        Game->>Game: inbox.closeAndDrain() -> DISCARD all pending items
        Game->>Game: events.Close(), close(stoppedCh)
    end

    App->>Bus: Close() (strictly last)
    App-->>App: errors.Join(runErr, extra errors)
```

### 6.3 Auth, WebSocket Handshake, Stage Entry, Kick-Old & Disconnect

```mermaid
sequenceDiagram
    participant Client as Browser Client
    participant REST as auth / character handlers
    participant WSH as wsHandler / hub / client
    participant Adapter as gameAdapter (adapter*.go)
    participant Game as Game / handler_stage

    Client->>REST: POST /api/auth/login {username, password}
    REST-->>Client: 200 OK {token, expires_at, account_id, username}

    Client->>WSH: WS upgrade (/ws)
    Note over WSH: trackConn checks closed & MaxConnections (512)<br/>Starts 5s auth timer
    Client->>WSH: req: session.handshake {token, character_id}
    WSH->>REST: ValidateToken + GetByIDAndAccount
    WSH->>WSH: hub.Add(c) (closes prior WS for same AccountID, 1008)
    WSH-->>Client: resp: session.handshake
    WSH->>Game: Bus.Publish(SessionConnected {Character}) -> gameInbox

    Note over Game: handleConnect -> sessionStateStageLoading<br/>(Player.EntityID = uuid.Nil)
    Game->>Adapter: Bus.Publish(StageLoadAssigned)
    Adapter-->>Client: evt: stage.load {stage_id, stage_name}

    Client->>Adapter: req: stage.loaded {stage_id}
    Adapter->>Game: Bus.Publish(StageLoadedRequested) -> gameInbox
    Note over Game: s.AddPlayer -> new ECS EntityID -> StageLoaded
    Game->>Adapter: StageSnapshotUpdated {Initial: true, LocalEntityID}
    Adapter-->>Client: evt: snapshot (reliable hub.Send)
    Game->>Adapter: PlayerJoinedStage -> others in stage

    Note over Client,WSH: On disconnect (LIFO defers)
    WSH->>WSH: defer hub.Remove(c.id)
    WSH->>Game: Bus.Publish(SessionDisconnected) -> gameInbox
    WSH->>WSH: defer releaseConn() (wg.Done runs AFTER Publish)
    Note over Game: removeBySession guards against kicked socket deleting new session
```

### 6.4 Incoming Gameplay Request (`player.move`) & Backpressure

```mermaid
sequenceDiagram
    participant Client as Browser Client
    participant Pump as client.readPump / writePump
    participant Adapter as gameAdapter
    participant Inbox as gameInbox
    participant Sim as Game.step -> handler_stage -> world.Movement

    Client->>Pump: req: player.move (request_id: "mv-1", x, z)
    Pump->>Adapter: handleInbound(sessionID, msg)
    Adapter->>Inbox: Bus.Publish(MoveRequested) -> enqueueGameplay
    alt Session cap (16) or Global cap (256) full, or Game faulted
        Inbox-->>Adapter: ActionRejected (RateLimited 1301 / ServerBusy 5001)
        Adapter-->>Pump: hub.Send(error frame, request_id: "mv-1")
    else Admitted
        Note over Inbox,Sim: Next tick (20 Hz): Game.step(dt)
        Sim->>Inbox: drainTickBatch()
        Sim->>Sim: movement.Move (bounds, collision, traversal/NavGrid)
        Sim->>Adapter: Bus.Publish(MoveResolved {CorrelationID: "mv-1"})
        Adapter-->>Pump: hub.Send(resp player.move)
        Sim->>Sim: step 2: world.Movement.Tick advances position
        Sim->>Adapter: step 4: StageSnapshotUpdated{Initial: false}
        Adapter-->>Pump: hub.SendSnapshot (1-slot latest-wins)
    end
```

### 6.5 Cross-Stage Portal Transition (`stage.EventBus`)

```mermaid
sequenceDiagram
    participant Client as Browser Client
    participant Adapter as gameAdapter
    participant Step as Game.step / handler_stage
    participant DoorSys as world.Door
    participant StageBus as stage.EventBus (s.Events)
    participant Handler as Game.handleStageTransition

    Client->>Adapter: req: door.open {target_id}
    Adapter->>Step: DoorOpenRequested -> gameInbox -> drainTickBatch()
    Step->>DoorSys: Open(stage, characterID, actorID, targetID)
    DoorSys->>StageBus: Emit(StageTransitionEvent)
    DoorSys-->>Step: return nil
    Step->>Adapter: InteractionResolved {Action: InteractionDoorOpen, Success: true}
    Adapter-->>Client: resp: door.open {success: true}

    Note over Step: step 2 finishes; step 3 calls g.events.Flush()
    Step->>StageBus: Flush()
    StageBus->>Handler: handleStageTransition(evt)
    Handler->>Handler: FromStage.RemovePlayer (destroys ECS entity, clears Player.EntityID)
    Handler->>Adapter: Bus.Publish(PlayerLeftStage) -> remaining players on FromStage
    Handler->>Handler: state = StageLoading (pendingStageID = destStage)
    Handler->>Adapter: Bus.Publish(StageLoadAssigned) -> transitioning client
    Adapter-->>Client: evt: stage.load (destination stage)
```

---

## 7. Client Architecture (`client/`)

The web client is a client-only SPA built with **SvelteKit 3, Svelte 5 (runes), TypeScript, Three.js, and Tailwind CSS 4**:

```text
client/src/
├── env.ts                  # PUBLIC_API_URL, PUBLIC_WS_URL
├── lib/
│   ├── auth/               # Credential validation, storage adapter, reactive session store
│   ├── components/         # Medieval UI kit (ui/) + auth/, lobby/, play/, knowledge/
│   ├── data/schema.ts      # Shared TypeScript types for data/stages & archetypes
│   ├── game/               # Pure Three.js StageEngine, entities, interactables, WorldController
│   ├── knowledge/          # Knowledge Atlas types, catalog adapter, radial layout, evaluation, controller
│   ├── net/                # REST auth/status/character clients & WebSocket GameConnection
│   └── protocol/           # Wire codec, actions, error codes, protocol.spec.ts
└── routes/                 # +, /login, /register, /lobby, /lobby/create, /play
```

* **`WorldController`** ([`world-state.svelte.ts`](../client/src/lib/game/world-state.svelte.ts)): manages live stage state, reconnect overlay, UI panel toggles (`I` Inventory, `K` Knowledge Atlas, `Escape` layered close), and disables `StageCanvas` input while modal overlays are open.
* **Protocol parity:** [`client/src/lib/protocol/protocol.spec.ts`](../client/src/lib/protocol/protocol.spec.ts) validates the TypeScript codec against the same [`docs/protocol-fixtures/`](protocol-fixtures/valid.json) golden JSON files verified by [`server/internal/protocol/protocol_test.go`](../server/internal/protocol/protocol_test.go).

### Knowledge Atlas (`client/src/lib/knowledge/`)

Integrated with server M4 progression (`GET /api/progression/catalog` with `Cache-Control: no-store`, `player.progression`, `technique.discover`, `loadout.update`, `technique.use`, `technique.toggle`):

* **Unified technique graph:** Techniques *are* the discoverable nodes (loaded from `data/techniques/`). No separate knowledge-node layer exists.
* **Deterministic 9-sector radial wheel ([`radial-layout.ts`](../client/src/lib/knowledge/radial-layout.ts)):** Walks `rightId` links around the closed clockwise ring (`Heavy Arms → Blades → Stealth → Marksmanship → Wildcraft → Artifice → Arcana → Restoration → Unarmed → Heavy Arms`) every `40°` with 9 adjacent seams (`Knight/Vanguard`, `Assassin/Rogue`, `Sniper/Stalker`, `Ranger/Hunter`, `Trapper/Alchemist`, `Spellwright/Enchanter`, `Sage/Mystic`, `Ascetic/Monk`, `Brawler/Grappler`). Radius scales strictly by each node's proficiency requirement inside 5 stratum rings (`0.0`, `20.0`, `40.0`, `60.0`, `80.0`); peers at the same requirement sit side by side.
* **Units & non-color cues:** All stored comparisons use server `uint16` tenths (`0–999`), formatted for display as `0.0–99.9` via `evaluation.ts`. Node states combine borders and seals (dashed + padlock = locked, double brass + spark = available, solid gold + check = discovered, chamfered octagon = multi-discipline seam node).
* **Loadout independence:** Discovering a technique never auto-equips it; loadout changes are validated separately at a Place of Contemplation.

---

## 8. Key Design Decisions (Distilled from ADRs 001–006)

1. **Single-writer game loop & bounded `gameInbox`** *(ADR 001)*
   * **Decision:** Keep all mutable world state strictly single-writer on `Game.Run` behind a mutex-protected, double-buffered FIFO slice (`gameInbox`) with separate gameplay (`16`/session, `256` global) and lifecycle (`1024`) bounds.
   * **Trade-off / Limit:** Zero locks inside ECS and gameplay systems, and race-free `enqueue` vs `closeAndDrain`. Cost: all active stages share one tick loop; accepted events are not guaranteed to execute if `Game` faults or stops before the next tick; `MaxSessionInboxSize` and `LifecycleInboxSize` use `game.Options` defaults (not yet exposed in `internal/config`).
2. **Synchronous app `events.Bus` & domain-owned leaf contracts** *(ADR 002)*
   * **Decision:** Keep `internal/events.Bus` synchronous and stdlib-only, place cross-module event types in `internal/network/events` and `internal/game/events`, and reserve `stage.EventBus` for tick-deferred intra-simulation facts.
   * **Trade-off / Limit:** Eliminates circular imports and lets `wsHandler.waitQuiescent` rely on synchronous `SessionDisconnected` enqueue completion. Deferred notes: (a) broadcast events currently carry `Recipients []uuid.UUID` computed in `Game`; (b) `gameAdapter` JSON-marshals and fans out synchronously on `Game.Run` — measure tick phase budgets before introducing async encoder goroutines.
3. **Wire protocol isolation in `network/adapter*.go`** *(ADR 003)*
   * **Decision:** Keep `internal/protocol` isolated inside `internal/network` (`adapter.go` + `adapter_*.go`). Cross-module contracts use typed enums (`InteractionAction`) and domain facts (`StageSnapshotUpdated.Initial`) rather than raw wire strings or `Reliable bool`.
   * **Trade-off / Limit:** `internal/game` tests run fast with zero JSON envelopes, at the cost of explicit switch mapping when adding actions. `stage.InteractableComponent.Action` still stores action strings loaded from `data/` JSON and converts at the snapshot boundary.
4. **Coordinator-owned shutdown & HTTP/WS quiescence** *(ADR 004)*
   * **Decision:** Make `App.Run` the sole coordinator for normal, fatal, and emergency shutdown, gating graceful `Game.Stop` on verified `Network.ShutdownStatus().Quiescent` (tracking both `wsHandler.wg` and `httpWG` since `http.Server.Shutdown` ignores hijacked WS connections and forgets requests after `httpServer.Close()`).
   * **Trade-off / Limit:** One-shot `Network.Start`/`Stop` (`idle → starting → started → stopped`) and split phase budgets prevent starvation or late disconnects after inbox closure. Go cannot forcibly preempt externally blocked HTTP/bus handlers; a shutdown timeout guarantees bounded waiting and honest unwinding status (`ErrIncompleteNetworkShutdown` / `ErrNetworkShutdownTimeout`).
5. **Shared `database/sql` storage & PostgreSQL portability** *(ADR 005)*
   * **Decision:** Domain packages depend only on narrow store interfaces; `internal/storage` implements shared portable ANSI SQL repositories parameterized by an unexported `dialect` (`sqliteDialect` using pure-Go `modernc.org/sqlite`, WAL mode, `MaxOpenConns(1)`). Embedded forward-only migrations verify SHA-256 checksums (`ErrMigrationChecksumMismatch`, `ErrUnknownMigrationVersion`; legacy pre-checksum rows explicitly marked `'legacy-unverified'`). Auth defaults to `BcryptHasher` (`8` chars min, `72` bytes max) across both SQLite and in-memory modes, storing only `SHA-256(token)`.
   * **Trade-off / Limit:** Adding PostgreSQL later only needs `dialect_postgres.go` (~50 lines). Applied SQL migrations are immutable; SQLite serializes writes through one connection.
6. **Unified `character_items` table & currency as an item** *(ADR 006)*
   * **Decision:** Store both inventory slots (`"0".."19"`) and named equipment slots (`"main_hand"`, `"head"`, etc.) in one `character_items` table discriminated by `container IN ('inventory', 'equipment')`, with SQL `CHECK` constraints (`instance_id IS NULL` for stackables, `quantity = 1` for non-stackables) and a partial unique index on `instance_id` preventing duplication globally. Model Gold Coins as a regular stackable item (`/currency/gold_coin`) rather than a parallel `characters.gold` column.
   * **Trade-off / Limit:** Equip/unequip/buy/sell/loot transfers execute atomically inside one SQL transaction with zero cross-table joins; shared guild banks or housing storage would merit dedicated tables later.

---

## 9. Asset Pipeline, Appearance Catalog & Stage Presentation Ownership

### Four-Tier Asset Source & Versioning Policy

| Tier | Location | Git Tracking | Role |
|---|---|---|---|
| 1. Third-party raw packs | `data/kitbash/` | **Gitignored** (local authoring only) | Unmodified source packs from external vendors; credited in [`CREDITS.md`](../CREDITS.md) and [`data/credits.json`](../data/credits.json). |
| 2. Authored stage sources | `data/stages/<slug>/*.blend` | **Tracked in Git** | Authoritative editable Blender files for each stage. Do not commit `.blend1` backups (gitignored). |
| 3. Reusable runtime assets | `data/assets/**` (e.g., `data/assets/characters/mod_*.glb`) | **Tracked in Git** | Shared GLBs served via `/api/assets/...` and composed at runtime across stages/characters. |
| 4. Stage runtime exports | `data/stages/<slug>/{visual,collision,traversal}.glb` | **Tracked in Git** | Deterministic runtime exports derived from the authored `.blend`; `visual.glb` is served to clients, while `collision.glb` and `traversal.glb` remain server-only. |

### Authoritative Character Appearance Catalog

* [`data/characters/appearance.json`](../data/characters/appearance.json) (`version: 1`) is the single source of truth for allowed body types, outfits (with `supports_pauldron` / `supports_hood` capability flags), hairstyles, skin/hair/outfit color palettes, defaults, and an optional `presets` map for future modular NPC appearances.
* Loaded and validated by the server at startup (and verified by `TestDataIntegrity`), exposed publicly at `GET /api/characters/appearance-catalog` (`Cache-Control: no-store`).
* Client [`character-appearance.ts`](../client/src/lib/game/character-appearance.ts) consumes the server catalog at runtime and keeps a bundled fallback (`DEFAULT_APPEARANCE_CATALOG`) parity-tested against `data/characters/appearance.json`.
* Character lifecycle rules: `MaxCharactersPerAccount = 3` is enforced atomically inside `CharacterStore.Create` (SQLite transaction) and under lock in `MemoryCharacterStore.Create`. `DELETE /api/characters/{id}` rejects active in-world characters with `409 Conflict` via `hub.IsCharacterActive`.

### Stage Presentation Metadata Ownership

* Authored stages declare optional rendering metadata (`background_color`, `hide_authored_shells`, `camera`, `lighting`, `atmosphere`) under `presentation` in `data/stages/<slug>/stage.json`.
* The server validates `presentation` on load and forwards it over `stage.load` (`LoadStagePayload.presentation`).
* Client [`stage-registry.ts`](../client/src/lib/game/stage-registry.ts) provides generic fallback defaults only; new authored stages require no client code changes.

### Known Rendering Trade-off

* **Modular skinned-mesh culling (`frustumCulled = false`):** [`character-visual-loader.ts`](../client/src/lib/game/character-visual-loader.ts) currently disables frustum culling on character `SkinnedMesh` instances to prevent animated bone-bound pop-out with quantized meshes. Revisit once reliable animated bounding spheres are computed or baked so off-screen NPCs can be culled cleanly at scale.
