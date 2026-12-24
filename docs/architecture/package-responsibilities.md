# Package Responsibilities & Where to Start

Use this guide when you want to add a feature or fix a bug and need to know **which package owns it**, **what each package must not do**, and **where to start editing**.

* For the big picture, see [Architecture Overview](overview.md).
* For the complete forbidden-import matrix and low-level lock rules, see [docs/SERVER_ARCHITECTURE.md](../SERVER_ARCHITECTURE.md).

---

## Quick Lookup: "If I want to build X, where do I start?"

| Goal | Start Here | Other Touchpoints |
|---|---|---|
| **Add a new player action** (e.g. emote, item use) | [`internal/protocol/actions.go`](../../server/internal/protocol/actions.go) & [`internal/game/events`](../../server/internal/game/events/events.go) | [`systems/`](../../server/internal/game/systems/), [`router.go`](../../server/internal/game/router.go), [`game.go`](../../server/internal/game/game.go), [`game_adapter.go`](../../server/internal/network/game_adapter.go), [`client/src/lib/protocol`](../../client/src/lib/protocol/index.ts), [`docs/NETWORK_PROTOCOL.md`](../NETWORK_PROTOCOL.md) |
| **Add a new ECS component** | [`internal/game/stage/components.go`](../../server/internal/game/stage/components.go) | [`loader.go`](../../server/internal/game/stage/loader.go) (if JSON-loaded); [`snapshot.go`](../../server/internal/game/snapshot.go) + [`game_adapter.go`](../../server/internal/network/game_adapter.go) (only if clients need to see it) |
| **Add or edit a stage, NPC, door, or archetype** | [`data/archetypes.json`](../../data/archetypes.json) or [`data/stages/`](../../data/stages/town_square.json) | Server reads `data/` cleanly on startup (no Go edit needed unless adding a brand-new component type); canonical archetype and item IDs intentionally use a leading `/` matching their relative file path (`/<dir>/<file>/<id>`) |
| **Change movement, doors, or dialogue rules** | [`internal/game/systems/`](../../server/internal/game/systems/) | [`internal/game/stage/stage.go`](../../server/internal/game/stage/stage.go) if changing shared interaction helpers |
| **Add an HTTP REST endpoint** | [`internal/network/network.go`](../../server/internal/network/network.go) | New or existing `*_handler.go` inside [`internal/network/`](../../server/internal/network/) |
| **Change login, registration, password rules, or token storage** | [`internal/auth/`](../../server/internal/auth/service.go) | [`internal/network/auth_handler.go`](../../server/internal/network/auth_handler.go) only if the HTTP request/response JSON changes |
| **Change character creation, attributes, or persistence** | [`internal/character/`](../../server/internal/character/character.go) | [`internal/network/character_handler.go`](../../server/internal/network/character_handler.go), [`internal/storage/`](../../server/internal/storage/), [`internal/game/stage/stage.go`](../../server/internal/game/stage/stage.go) (`stage.Player`) |
| **Change WebSocket auth timeout, send buffers, or connection limit** | [`internal/network/ws_handler.go`](../../server/internal/network/ws_handler.go) or [`client.go`](../../server/internal/network/client.go) | [`internal/config/config.go`](../../server/internal/config/config.go) + [`cmd/server/main.go`](../../server/cmd/server/main.go) if exposing a new `.env` / CLI flag |
| **Change simulation tick rate, inbox limits, or shutdown ordering** | [`internal/game/game.go`](../../server/internal/game/game.go), [`inbox.go`](../../server/internal/game/inbox.go), [`internal/app/app.go`](../../server/internal/app/app.go) | [`docs/SERVER_ARCHITECTURE.md`](../SERVER_ARCHITECTURE.md) |
| **Add an environment variable or CLI flag** | [`internal/config/config.go`](../../server/internal/config/config.go) | [`cmd/server/main.go`](../../server/cmd/server/main.go), [`server/.env.example`](../../server/.env.example), [`server/README.md`](../../server/README.md) |

---

## Package Boundaries

### [`cmd/server`](../../server/cmd/server/main.go)
* **Owns:** Process entry point, build-time `Version`, OS signal listener (`SIGINT`/`SIGTERM`), module construction.
* **Responsible for:** Loading `config`, opening/migrating `storage.DB` (when `DB_DRIVER=sqlite`), creating `logger`, `events.Bus`, `auth.Service`, `network.Network`, `game.Game`, and `app.App`, running `application.Run(ctx)`, and closing `storage.DB` on exit.
* **Should NOT do:** Business logic, HTTP handling, game rules, or shutdown coordination beyond canceling `ctx`.
* **Key dependencies:** Imports `config`, `logger`, `events`, `auth`, `storage`, `network`, `game`, and `app`.

### [`internal/config`](../../server/internal/config/config.go)
* **Owns:** Reading and validating `.env` / environment / CLI configuration into typed structs (`Config`).
* **Should NOT do:** Hold runtime state, open connections, or be imported by any package other than `cmd/server`.

### [`internal/app`](../../server/internal/app/app.go)
* **Owns:** Top-level application lifecycle coordination (`App.Run`).
* **Responsible for:** Ordered startup (`Game` -> `Network`), startup rollback, listening for `ctx.Done()` / `fatalErr` / `game.Fatal()`, splitting `ShutdownTimeout`, checking `Network.ShutdownStatus()`, enforcing `Network` -> `Game` -> `events.Bus` shutdown, switching to `Game.EmergencyStop` (`ErrIncompleteNetworkShutdown` / `ErrNetworkShutdownTimeout`) when Network fails or times out, and joining errors cleanly.
* **Should NOT do:** Inspect WebSocket messages, game entities, or auth credentials.
* **Key dependencies:** `events`, `game`, `network`, `logger`.

### [`internal/logger`](../../server/internal/logger/logger.go)
* **Owns:** The server's structured `slog` wrapper (`Logger`, typed `Field` constructors, `WithModule`).
* **Should NOT do:** Read global config directly or import other internal modules.

### [`internal/events`](../../server/internal/events/bus.go)
* **Owns:** The app-scoped synchronous pub/sub `Bus`.
* **Responsible for:** Concurrent handler registration (`On[T]`), idempotent unsubscription, snapshotting matching handlers under `RLock` and calling them outside locks (`Publish`), and terminal `Close()`.
* **Should NOT do:** Know anything about sessions, gameplay, or protocol types (stdlib only).

### [`internal/auth`](../../server/internal/auth/service.go)
* **Owns:** Account registration, credential hashing/verification (`BcryptHasher` by default across both `New` and `NewInMemory`), Bearer session token creation, lookup, expiration, and revocation.
* **Responsible for:** Enforcing username/password rules and delegating persistence through narrow store interfaces (`AccountStore`, `TokenStore`, `PasswordHasher`).
* **Should NOT do:** Know HTTP status codes, JSON envelopes, WebSockets, SQL, or `events.Bus`.

### [`internal/item`](../../server/internal/item/item.go)
* **Owns:** Static item catalog definitions (`ItemDefinition`, `WeaponStats`, `ArmorStats`, `MaxStack`), UUID-backed individual instance identifiers (`ItemID`), merchant shop definitions (`MerchantCatalog`), JSON catalog loading/validation (`LoadCatalog`, `LoadMerchantCatalog`), and item-level helpers (`IsStackable`, `IsEquippable`, `NewItemInstance`).
* **Should NOT do:** Know ECS entities, HTTP/WebSockets, inventory containers, or SQL storage.

### [`internal/character`](../../server/internal/character/character.go)
* **Owns:** Persistent, account-owned `Character` domain records (`CharacterID`, `OwnerID`, `Name`, attributes, respecialization cooldown), attribute validation, `ItemRecord`/`ItemStore` persistence contracts (`MemoryItemStore`), and `character.Service` / `character.Repository`.
* **Should NOT do:** Know HTTP status codes, JSON envelopes, WebSockets, SQL, or ECS world entities.

### [`internal/progression`](../../server/internal/progression/disciplines.go)
* **Owns:** Canonical 9-discipline closed ring (`Heavy Arms → Blades → Stealth → Marksmanship → Wildcraft → Artifice → Arcana → Restoration → Unarmed`), 9 adjacent seams, `uint16` `0–999` proficiency values, strata and global specialization capacities (`30/55/75/90/100`), mastery formulas and summaries, `AwardTable` and fixed-award helpers, strict JSON technique catalog loading/validation (`LoadCatalog` from `data/techniques/`), single-step discovery and atomic loadout validation, equipment compatibility checks, and `CharacterState` lifecycle helpers (including `TickActiveEffects`).
* **Should NOT do:** Know ECS entities, SQL storage, HTTP/WebSockets, or `events.Bus`.

### [`internal/storage`](../../server/internal/storage/db.go)
* **Owns:** Shared portable SQL stores (`AccountStore`, `TokenStore`, `CharacterStore`, `CharacterItemStore`, `CharacterProgressionStore`), embedded forward-only checksum-verified SQL migrations (`migrations/`), and dialect isolation (`dialect` + `dialect_sqlite.go`).
* **Responsible for:** Opening and migrating the configured database (`sqlite`, verifying migration SHA-256 checksums and rejecting unknown future versions), pruning expired auth sessions on startup, persisting unified `character_items`, `character_disciplines` (rejecting missing rows as integrity errors), `character_discovered_techniques`, and atomic `character_loadout` rows transactionally, mapping SQL constraint violations cleanly to domain errors (`auth.ErrUsernameTaken`, `character.ErrNameTaken`, `character.ErrDuplicateItemInstance`, `progression.ErrDuplicateTechnique`), and allowing a future `postgres` dialect without changing store code.
* **Should NOT do:** Know HTTP/WebSockets, game simulation ticks, or business validation rules (owned by `auth` / `character` / `game`).

### [`internal/protocol`](../../server/internal/protocol/protocol.go)
* **Owns:** The wire envelope (`Message`), `MsgRequest`/`MsgResponse`/`MsgEvent`, wire action strings (`Action*`), JSON payload structs, payload validation, and 4-digit CSNN `ErrorCode`s.
* **Should NOT do:** Contain business logic or import other `internal/*` packages. Must stay aligned with [`client/src/lib/protocol/index.ts`](../../client/src/lib/protocol/index.ts) and [`docs/NETWORK_PROTOCOL.md`](../NETWORK_PROTOCOL.md).

### [`internal/network`](../../server/internal/network/network.go) & [`internal/network/events`](../../server/internal/network/events/events.go)
* **Owns:** HTTP router (`/api/*`, including `/api/auth/*` and `/api/characters`), CORS/logging middleware, active WebSocket connections (`hub`, `client`), 5-second handshake gate (`wsHandler`), transport lifecycle events (`SessionConnected`, `SessionDisconnected`), and protocol translation ([`game_adapter.go`](../../server/internal/network/game_adapter.go)).
* **Responsible for:** Admitting connections within `MaxConnections`, calling `AuthService` and `CharacterService` (validating `character_id` ownership during handshake), enforcing one socket per account, prioritizing `reliable` frames over 1-slot `snapshots`, tracking HTTP and WS handlers to report honest `ShutdownStatus()` / `IsQuiescent()`, signaling `Ready()`, and converting wire frames <-> `game/events`.
* **Should NOT do:** Track stage state, validate gameplay rules (range, locks, bounds), or import `internal/game` implementation packages.
* **Key dependencies:** `auth` and `character` (REST handlers and `wsHandler` use narrow `AuthService` / `CharacterService` interfaces), `events`, `network/events`, `game/events`, `protocol`, `logger`.

### [`internal/game`](../../server/internal/game/game.go) & [`internal/game/events`](../../server/internal/game/events/events.go)
* **Owns:** Simulation loop (`Game.Run`), `gameInbox`, session-to-stage mapping (`sessionRegistry`), domain request routing (`router`), client-safe snapshot projection (`snapshot.go`), and pure gameplay event contracts (`game/events`).
* **Responsible for:** Protecting mutable world state on a single goroutine, enforcing backpressure limits (`MaxSessionInboxSize`, `InboxBufferSize`, `LifecycleInboxSize`), entering faulted disconnect-draining mode on fatal overflow, and driving `step(dt)`.
* **Should NOT do:** Parse JSON envelopes, touch HTTP/WebSockets, read `config`, or import `internal/protocol` or `internal/auth`.

### [`internal/game/stage`](../../server/internal/game/stage/stage.go) & [`internal/game/systems`](../../server/internal/game/systems/)
* **Owns (`stage`):** Stage containers (`Stage`), `stage.Player` (binding persistent `character.Character` data, `Inventory`, and `Equipment` to the ephemeral ECS `EntityID`), the generic ECS (`Store`, `Query`, `Component`), `InventoryComponent` and `EquipmentComponent` transfer invariants, `LootContainerComponent`, `Transform` math, world JSON loading (`LoadCatalog`), and the tick-deferred `stage.EventBus`.
* **Owns (`systems`):** Focused gameplay rules (`Movement`, `Door`, `Dialogue`, `Attack`, `AI`, `Damage`, `Respawn`, `Pickup`, `Loot`, `Merchant`, `Consumable`, `Technique`, `ResourceRegen`) operating directly on `*stage.Stage` and emitting internal stage events onto `s.Events`.
* **Should NOT do:** Manage goroutines, locks across stages, WebSockets, or `internal/events.Bus`.

---

For the step-by-step checklist for wiring a brand-new player action from wire protocol through tests, see [Contributor Recipe in docs/SERVER_ARCHITECTURE.md](../SERVER_ARCHITECTURE.md#7-contributor-recipe-adding-a-new-player-action).
