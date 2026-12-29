# Freelands — Architecture Overview

This document explains how the Freelands server is put together, what each major part owns, how those parts talk to one another, and why the boundaries exist.

If you want to walk through the code file by file starting from `main()`, read the [Guided Code Tour](../getting-started/code-tour.md) next.

---

## 1. Repository at a Glance

The repository is split into four top-level folders:

```text
freelands/
├── client/   # SvelteKit + TypeScript + Three.js / Threlte 3D browser client
├── data/     # Shared archetype and stage JSON world definitions
├── docs/     # Design doc, network wire spec, and architecture guides
└── server/   # Authoritative Go game server (the focus of this document)
```

Why "authoritative server"? The browser client sends player *requests* ("move to X, Z", "open this door", "send this chat message"). The Go server validates every rule, updates the world state, and broadcasts what actually happened back to connected players.

---

## 2. Major Parts of the Server

Inside [`server/`](../../server/), the application is organized around a small set of focused internal modules:

| Component | Path | What it is responsible for |
|---|---|---|
| **Composition Root** | [`cmd/server/main.go`](../../server/cmd/server/main.go) | Loads configuration, builds every module, wires them together, listens for `SIGINT`/`SIGTERM`, and calls `App.Run`. |
| **Config & Logger** | [`internal/config`](../../server/internal/config/config.go), [`internal/logger`](../../server/internal/logger/logger.go) | Loads `.env` / environment / CLI settings into typed structs; wraps Go's `slog` logger with explicit `Options` injection. |
| **Application** | [`internal/app`](../../server/internal/app/app.go) | Owns the server startup sequence (`Game` -> `Network`), handles fatal errors, and coordinates ordered shutdown (`Network` -> `Game` -> shared `events.Bus`). |
| **Authentication** | [`internal/auth`](../../server/internal/auth/service.go) | Registers accounts, hashes/verifies passwords (`BcryptHasher`), issues and revokes Bearer session tokens. Knows nothing about HTTP, WebSockets, or SQL. |
| **Characters** | [`internal/character`](../../server/internal/character/character.go) | Owns persistent, account-owned `Character` domain records (name, attributes, respecialization cooldown) and repository/service validation. Knows nothing about HTTP, WebSockets, SQL, or ECS stages. |
| **Storage** | [`internal/storage`](../../server/internal/storage/db.go) | Runs embedded SQL migrations and implements shared ANSI SQL stores (`AccountStore`, `TokenStore`, `CharacterStore`) over `database/sql` behind a pluggable dialect (`sqlite` today, `postgres` later). |
| **Network** | [`internal/network`](../../server/internal/network/network.go) | Runs the HTTP REST endpoints (`/api/info`, `/api/health`, `/api/auth/*`, `/api/characters`), upgrades WebSocket connections (`/ws`), gates every socket on a 5-second handshake (validating token + `character_id` ownership), tracks active clients, and translates wire JSON. |
| **Protocol** | [`internal/protocol`](../../server/internal/protocol/protocol.go) | Defines the JSON message envelope (`request` / `response` / `event`), action names, payload structs, and 4-digit error codes shared with the TypeScript client. |
| **Shared Event Bus** | [`internal/events`](../../server/internal/events/bus.go) | Synchronous in-process pub/sub bus connecting `Network` and `Game` without importing each other's implementation packages. |
| **Game Simulation** | [`internal/game`](../../server/internal/game/game.go) | Runs the fixed-rate simulation loop (`20 Hz` by default), protects its state behind an internal inbox queue (`gameInbox`), tracks active player sessions, routes gameplay requests, ticks systems, and builds snapshots. |

Notice also the foundation and domain contract subpackages:
* [`internal/network/events`](../../server/internal/network/events/events.go) — defines transport session events (`SessionConnected`, `SessionDisconnected`).
* [`internal/game/events`](../../server/internal/game/events/events.go) — defines gameplay requests (`MoveRequested`, `DoorOpenRequested`, etc.) and gameplay outcomes (`MoveResolved`, `StageSnapshotUpdated`, `ActionRejected`, etc.).
* [`internal/game/ecs`](../../server/internal/game/ecs/ecs.go) — provides the pure, generic, single-threaded ECS `Store` and `Query`.
* [`internal/game/spatial`](../../server/internal/game/spatial/bounds.go) — provides 3D math, bounds, GLB collision/traversal loaders, and `NavGrid` pathfinding.
* [`internal/game/stage`](../../server/internal/game/stage/stage.go) — defines stage world state, ECS components (`components_*.go`), data loaders (`loader*.go`), and the game-internal `stage.EventBus` (plus `stage.StageTransitionEvent`, `DoorOpenedEvent`, etc.).

---

## 3. Component Diagram

```mermaid
flowchart TD
    Main["cmd/server/main.go (Composition Root)"] --> Config["internal/config"]
    Main --> App["internal/app (App.Run)"]

    App --> Network["internal/network (HTTP, WS, hub, client)"]
    App --> Game["internal/game (Game Loop + gameInbox)"]
    App --> Bus["internal/events (App-Scoped Bus)"]

    Network -->|"Calls AuthService interface"| Auth["internal/auth (Accounts & Tokens)"]
    Network -->|"Calls CharacterService interface"| Character["internal/character (Persistent Characters)"]
    Auth --> Storage["internal/storage (SQLite / SQL)"]
    Character --> Storage
    Network -->|"Translates wire JSON in adapter*.go"| Protocol["internal/protocol (Wire Contract)"]

    Network <-->|"Publishes & subscribes via"| Bus
    Game <-->|"Publishes & subscribes via"| Bus

    Network -.->|"Owns"| NetEvents["internal/network/events"]
    Game -.->|"Owns"| GameEvents["internal/game/events"]

    Game --> Stage["internal/game/stage (Stages, components_*.go, stage.EventBus)"]
    Game --> Systems["internal/game/systems (world, combat, npc, items)"]
    Stage --> ECS["internal/game/ecs (Store, Query)"]
    Stage --> Spatial["internal/game/spatial (Collision, Traversal, NavGrid)"]
    Stage --> Character
    Systems --> Stage
    Data["data/ (archetypes.json, stages/*)"] -->|"Loaded at Game.Start"| Stage
```

---

## 4. How the Parts Communicate

Instead of letting every package call methods on every other package directly, Freelands uses three explicit communication paths:

### 1) Direct method calls across a narrow interface (`Network` -> `Auth`)
When a player registers, logs in, logs out, or presents a handshake token, `Network` needs an immediate synchronous answer. [`internal/network/auth.go`](../../server/internal/network/auth.go) defines a 4-method `AuthService` interface (`Register`, `Login`, `Logout`, `ValidateToken`), and `main.go` passes `*auth.Service` to `network.New(...)`. `Network` never depends on how accounts or tokens are stored internally.

### 2) Cross-module pub/sub on `events.Bus` (`Network` <-> `Game`)
`Network` and `Game` must **not** import each other's implementation packages (if they did, you would get tight coupling or circular imports). Instead:
* Both receive the same `*events.Bus` instance constructed in `main.go`.
* [`internal/events/bus.go`](../../server/internal/events/bus.go) delivers published events synchronously on the caller's goroutine (under a read-lock snapshot, invoking handlers outside the lock so nested `Publish` and `unsubscribe` calls cannot deadlock).
* Neither module owns raw WebSocket frames inside `Game`: [`internal/network/adapter.go`](../../server/internal/network/adapter.go) (and `adapter_*.go`) is the **sole** place in the server that reads `internal/protocol` envelopes, turns valid requests into pure `game/events` structs, and encodes outgoing `game/events` facts back into WebSocket frames.

**Why are there three packages named `events`?** Each one sits at a different architectural layer:
1. `internal/events` is the generic delivery bus itself (it knows nothing about sessions or gameplay).
2. `internal/network/events` defines network-owned session events (`SessionConnected`, `SessionDisconnected`).
3. `internal/game/events` defines game-owned requests and gameplay facts (`MoveRequested`, `StageLoadAssigned`, `ActionRejected`, etc.).

### 3) Tick-deferred gameplay events inside `Game` (`stage.EventBus`)
Some gameplay actions trigger follow-up domain reactions inside the simulation — for example, opening a portal door moves a player into a different stage. Rather than modifying stage player maps in the middle of a system call, systems emit domain events onto `s.Events` ([`internal/game/stage/event_bus.go`](../../server/internal/game/stage/event_bus.go)). Those events sit queued until step 3 of the simulation tick (`g.events.Flush()`), when `Game.handleStageTransition` executes safely on the simulation goroutine.

---

## 5. Data Ownership

One rule keeps concurrency manageable in the Go server: **mutable state has a single owner.**

| Data | Owner | How other code interacts with it |
|---|---|---|
| Accounts & Bearer session tokens | [`auth.Service`](../../server/internal/auth/service.go) backed by [`storage.DB`](../../server/internal/storage/db.go) (`sqlite`) or in-memory stores | Accessed via `AuthService` methods; SQLite serializes DB access via `MaxOpenConns(1)` in WAL mode. |
| Persistent character records | [`character.Service`](../../server/internal/character/service.go) backed by [`storage.DB`](../../server/internal/storage/db.go) or in-memory stores | Accessed via `CharacterService` for `/api/characters` and WS handshake ownership checks; passed into `Game` as value snapshots on `SessionConnected`. |
| Active HTTP server & WebSocket connections | [`network.Network`](../../server/internal/network/network.go), `hub`, `wsHandler`, `client` | `client` goroutines own socket I/O; `hub.mu` coordinates active connection lookup/removal. |
| Pending events waiting for a simulation tick | [`gameInbox`](../../server/internal/game/inbox.go) | Producers call `enqueue` from `events.Bus` callbacks; `Game.Run` takes batches once per tick under `inbox.mu`. |
| World stages, entities, components, player sessions, tick count | [`game.Game`](../../server/internal/game/game.go) | Mutated **only** by the single `Game.Run` goroutine (and `Game`'s shutdown finalizer after `Run` exits). Zero locks inside ECS stores or gameplay systems. |
| World templates & stage definitions on disk | [`data/`](../../data/archetypes.json) JSON files | Read once at startup in `Game.Start()` via [`stage.LoadCatalog`](../../server/internal/game/stage/loader.go) (`loader_*.go`). |

Because `Game.Run` is the only goroutine allowed to read or write ECS components and stage maps, gameplay systems (`Movement`, `Door`, `Dialogue`) can be written as straightforward, single-threaded Go code without worrying about locks or data races.

### Identity Model: Character vs. Player vs. ECS Entity

Freelands strictly separates persistent character records from live world entities:

* **`Character` ([`internal/character`](../../server/internal/character/character.go)):** Persistent, account-owned data (`CharacterID`, `OwnerID`, `Name`, attributes, respecialization cooldown) stored in SQL/memory and managed over `/api/characters`. It exists independently of whether the player is online or in any stage.
* **ECS `Entity` (`stage.EntityID` in `Stage.ECS`):** Ephemeral runtime representation of a character (or NPC/object) inside a single `Stage`'s ECS world (transform, movement, health). Its UUID is distinct from `CharacterID`: it is created when entering a stage (`Stage.AddPlayer`) and destroyed when leaving or transitioning (`Stage.RemovePlayer`).
* **`Player` ([`stage.Player`](../../server/internal/game/stage/stage.go)):** The runtime glue binding persistent `Character` data to its live ECS `EntityID` inside the runtime world. `playerSession` holds `*stage.Player` across stage transitions while `EntityID` is cleared (`uuid.Nil`) on exit and re-created upon spawning into the destination stage.

---

## 6. Why the Major Boundaries Are Structured This Way

* **Configuration stops at `main.go`:** Only `cmd/server/main.go` imports `internal/config`. Every internal package takes its own plain `Options` struct (`auth.Options`, `network.Options`, `game.Options`, `app.Options`, `logger.Options`), making modules easy to reuse and test in isolation.
* **The simulation sits behind `gameInbox`:** WebSocket connections each run in their own goroutines. Letting socket goroutines mutate ECS entities directly would require fine-grained locking everywhere. Instead, inbound events enter `gameInbox` atomically and run in causal FIFO order on the single simulation goroutine, with per-session and global gameplay limits (`MaxSessionInboxSize` = `16`, `InboxBufferSize` = `256` by default), an explicit lifecycle bound (`LifecycleInboxSize` = `1024`), and explicit `faulted`, graceful/emergency `stopping`, and `closed` admission states.
* **Protocol isolation enables fast unit tests:** Because `internal/game` never imports `internal/protocol`, `internal/game` tests can test movement, portals, locked doors, NPC dialogue, backpressure, and shutdown ordering directly against Go structs (`InteractionAction`, `EntityView`, `ActionRejected`) without spinning up HTTP servers or encoding JSON.
* **`App` owns the lifecycle ordering (`Network` -> `Game` -> `Bus`):** On shutdown — even if `Game` hits a fatal condition such as disconnect queue overflow — `Game` enters a non-operational *faulted* mode instead of prematurely closing its inbox. `App` stops `Network` first (enforcing one-shot `Start`/`Stop` guarantees), checks `Network.ShutdownStatus()` (covering both HTTP request handlers and active WebSocket handlers publishing `SessionDisconnected`), enters `Game.EmergencyStop` if quiescence times out (`ErrNetworkShutdownTimeout`), is canceled, or fails (`ErrIncompleteNetworkShutdown`), and closes `events.Bus` strictly last.

---

## 7. Current Behavior vs. Future Possibilities

To avoid mistaking planned features for current guarantees, here is what exists **right now**:

| Area | Implemented Today | Future Direction (Not Yet Built) |
|---|---|---|
| **Accounts & tokens** | Persisted in SQLite (`DB_DRIVER=sqlite`, default `var/freelands.db`) using `BcryptHasher` and SHA-256 `token_hash` via shared portable SQL stores behind `AccountStore` / `TokenStore` (`memory` optional outside production). | Add `dialect_postgres.go` for `DB_DRIVER=postgres` without rewriting shared repositories. |
| **Player identity** | Persistent `Character` records (`internal/character`) owned by accounts, selected at WS handshake (`character_id`), and bound to ephemeral ECS entities (`EntityID`) via `stage.Player`. | Character deletion, respecialization endpoints, and persisting runtime character state back to storage. |
| **Wire format** | UTF-8 JSON envelopes (`internal/protocol`) over HTTP/1.1 + WebSocket. | Binary wire codec behind the same `adapter.go` / `adapter_*.go` boundary. |
| **World & topology** | Single server process loading all JSON stages from `data/` into memory at startup. | Persistent world state, combat/inventory systems, additional stages. |
| **Queue & connection limits** | `Network.Options.MaxConnections` (`512`), `Game.Options.MaxSessionInboxSize` (`16`), `Game.Options.LifecycleInboxSize` (`1024`) use constructor defaults (`cmd/server/main.go` currently passes `InboxBufferSize` from config, not the newer bounds). | Exposing additional tuning flags in `internal/config` if operators need to override defaults via `.env` / CLI. |

---

## Further Reading

* **Next recommended read:** [Guided Code Tour](../getting-started/code-tour.md) — walk through the real files in execution order.
* **Where code lives:** [Package Responsibilities](package-responsibilities.md) — quick lookup for where to add features.
* **Sequence diagrams:** [Execution Flows](flows.md) — startup, shutdown, connect/disconnect, gameplay, and cross-stage transitions.
* **Go idioms in this repo:** [Go Concepts Used in Freelands](../getting-started/go-concepts.md) — interfaces, channels, mutexes, atomics, generics, and `-race`.
* **Why things are shaped this way:** [Architecture Decision Records](../decisions/)
* **Deep technical reference:** [docs/SERVER_ARCHITECTURE.md](../SERVER_ARCHITECTURE.md) — full lock-order tables, shutdown edge cases, and checklist for adding a new action.
* **Wire protocol specification:** [docs/NETWORK_PROTOCOL.md](../NETWORK_PROTOCOL.md) — REST endpoints, JSON envelopes, and CSNN error codes.
* **Contributing:** [CONTRIBUTING.md](../../CONTRIBUTING.md)
