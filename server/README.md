# Freelands — Game Server

Authoritative, server-driven multiplayer simulation written in Go.

## Project Structure

```text
server/
├── cmd/server/main.go             # Composition root, config mapping, and build-time Version
├── internal/
│   ├── arch_test.go               # Automated import-boundary check across production .go files
│   ├── app/                       # Lifecycle orchestrator (Game -> Network start, Network -> Game -> Bus stop)
│   ├── auth/                      # Transport-free domain auth service and swappable stores/hashers
│   ├── character/                 # Persistent account-owned Character records and repository/service
│   ├── config/                    # .env + env + CLI config loading and validation (imported only by main)
│   ├── dialogue/                  # Data-driven NPC dialogue definitions and JSON loader
│   ├── events/                    # Pure app-scoped synchronous pub/sub bus (stdlib only)
│   ├── item/                      # Item and merchant definitions, instances, and JSON loaders
│   ├── logger/                    # Self-contained structured logger with typed fields and explicit DI
│   ├── progression/               # Disciplines, knowledge, mastery curves, and XP awards
│   ├── quest/                     # Quest definitions, state transitions, and JSON loader
│   ├── storage/                   # Shared SQL repositories, embedded migrations, and SQLite dialect
│   ├── game/
│   │   ├── ecs/                   # Pure generic single-threaded ECS Store and Query
│   │   ├── events/                # Pure gameplay domain requests and facts (zero protocol)
│   │   ├── spatial/               # 3D math, stage bounds, collision/traversal GLB loaders, NavGrid
│   │   ├── game.go                # Game struct (catalogs, stores, sys, rt), options, and lifecycle
│   │   ├── inbox.go               # Mutex-protected double-buffered FIFO gameInbox with backpressure
│   │   ├── router.go              # Domain action router + handler_*.go domain guards/dispatch
│   │   ├── sessions.go            # Active player session registry with kick-old eviction safety
│   │   ├── snapshot.go            # Domain EntityView snapshot builders
│   │   ├── stage/                 # Stage world state, components_*.go, event_bus.go, loader*.go
│   │   └── systems/               # Partitioned gameplay systems:
│   │       ├── world/             #   movement.go, door.go, respawn.go
│   │       ├── combat/            #   attack.go, damage.go, technique.go, weapon.go, ai.go, resource_regen.go
│   │       ├── npc/               #   dialogue.go, quest.go, merchant.go, npc_ai.go
│   │       └── items/             #   consumable.go, loot.go, pickup.go
│   ├── network/
│   │   ├── events/                # Transport session lifecycle events (SessionConnected / SessionDisconnected)
│   │   ├── network.go             # HTTP server struct, options, and lifecycle (routes.go, lifecycle.go)
│   │   ├── adapter.go             # Protocol codec bridging wire JSON and game/events (+ adapter_*.go)
│   │   ├── auth.go                # REST auth endpoints (/auth/register, /auth/login, /auth/logout, /auth/me)
│   │   ├── character_handler.go   # REST character endpoints (/characters)
│   │   ├── progression_handler.go # REST progression endpoints
│   │   ├── stage_assets_handler.go# Static GLB stage asset serving
│   │   ├── ws_handler.go          # WebSocket upgrade, 5s token handshake gate, session event publishing
│   │   ├── hub.go                 # Active WebSocket client registry and single-session-per-account policy
│   │   ├── client.go              # Per-connection read/write pumps (Reliable + droppable Snapshots)
│   │   └── cors.go / health.go / info.go / logging.go
│   └── protocol/                  # Shared wire envelope, actions, CSNN errors, and payloads_*.go
├── .air.toml                      # Live-reload config watching server/ and ../data/
├── .env.example                   # Documented environment variable defaults
├── .golangci.yml                  # golangci-lint v2 configuration used in CI
└── go.mod
```

## Architecture

* **Learning the server?** Start with [Architecture Overview](../docs/architecture/overview.md), [Guided Code Tour](../docs/getting-started/code-tour.md), [Package Responsibilities](../docs/architecture/package-responsibilities.md), and [Execution Flows](../docs/architecture/flows.md).
* **Deep technical reference:** [docs/SERVER_ARCHITECTURE.md](../docs/SERVER_ARCHITECTURE.md) covers exact lock ownership, `gameInbox` backpressure, quiescence guarantees, and shutdown invariants.
* **Contributing & tests:** See [CONTRIBUTING.md](../CONTRIBUTING.md).

- **Self-contained modules & domain-owned events:** Each internal module (`logger`, `auth`, `character`, `network`, `game`, `app`) defines its own `Options` struct, and only `cmd/server/main.go` imports `internal/config`. Synchronous 1-way RPCs (`network` → `auth` / `character`) use narrow consumer interfaces. Runtime cross-module events travel over `internal/events.Bus` (pure stdlib) using domain-owned leaf contracts in `internal/network/events` and `internal/game/events`; `internal/network/adapter.go` (and `adapter_*.go`) is the sole module component translating `internal/protocol` wire JSON. Boundaries are enforced automatically by `internal/arch_test.go`.
- **Game-scoped deferred bus (`internal/game/stage.EventBus`):** Intra-simulation gameplay domain facts (`StageTransitionEvent`, `DoorOpenedEvent`, `NPCSpokeEvent`, etc.) remain scoped inside `game` and flush deterministically at the end of each simulation tick.
- **WebSocket auth gate (`internal/network`):** Unauthenticated sockets must send a valid `session.handshake` with a login Bearer `token` within `SERVER_WS_AUTH_TIMEOUT` (default `5s`) before joining `hub` or publishing `netevents.SessionConnected`. Active WebSocket admission is capped (`network.Options.MaxConnections`, default `512`), and duplicate logins for the same account evict the previous connection.
- **Stage-per-world simulation (`internal/game`):** Each `stage.Stage` owns an isolated ECS `Store`, entities, spawn points, and players. `Game` runs a single-goroutine tick loop over its bounded `gameInbox` (separate bounded capacities for queued gameplay work vs lifecycle events) and active stages without cross-stage locks.

### Simulation Tick (`Game.step`)

Each tick (`GAME_TICK_RATE_HZ`, default `20 Hz`):

1. **`drainTickBatch()`** — swaps the double-buffered FIFO `gameInbox` and processes queued `netevents.SessionConnected`, `netevents.SessionDisconnected`, and `game/events` request handlers, dispatching gameplay actions and publishing pure domain facts (`MoveResolved`, `InteractionResolved`, `ChatMessageBroadcast`, etc.).
2. **Tick systems** — advances active stages through ordered `tickSystem`s (e.g. `systems.Movement`).
3. **`events.Flush()`** — delivers deferred domain events buffered on `stage.EventBus` (e.g. `StageTransitionEvent`).
4. **`broadcastSnapshots()`** — encodes active stage snapshots onto each loaded player's 1-slot latest-wins `Snapshots` channel.

## Running Locally

```bash
cd server

# Standard run
go run ./cmd/server

# CLI options
go run ./cmd/server --help

# Live reload (watches server/ and ../data/)
air
```

Endpoints (mounted under `SERVER_API_ENDPOINT`, default `/api`, and `SERVER_WEBSOCKET_ENDPOINT`, default `/ws`):

- `GET /api/info` — server metadata, protocol version, and endpoint paths
- `GET /api/health` — JSON health and uptime check
- `POST /api/auth/register` — create account (`username`, `password`)
- `POST /api/auth/login` — obtain Bearer session token
- `POST /api/auth/logout` — revoke Bearer token and disconnect active WebSocket
- `GET /api/auth/me` — validate Bearer token and return current `{ account_id, username }`
- `GET /ws` — authenticated WebSocket gameplay endpoint

## Configuration

Loaded in precedence order: defaults < `.env` / `server/.env` < environment variables < CLI flags. See [server/.env.example](.env.example).

| Env Variable | CLI Flag | Default | Description |
|---|---|---|---|
| `APP_NAME` | `--app-name` | `Freelands` | Application display name reported by `/info` |
| `APP_ENV` | `--env` | `development` | `development`, `staging`, or `production` (rejects `*` CORS in `production`) |
| `APP_DEBUG` | `--debug` | `false` | Enables debug diagnostics (including source file/line in logs) |
| `LOG_LEVEL` | `--log-level` | `info` | `debug`, `info`, `warn`, or `error` (`server/.env` sets `debug`) |
| `LOG_FORMAT` | `--log-format` | `text` | `text` or `json` |
| `AUTH_TOKEN_TTL` | `--auth-token-ttl` | `24h` | Session token lifetime |
| `DB_DRIVER` | `--db-driver` | `sqlite` | Storage driver (`sqlite` or `memory`; `memory` rejected in `production`) |
| `DB_DSN` | `--db-dsn` | `var/freelands.db` | Database connection string or SQLite file path |
| `SERVER_HOST` | `-H`, `--host` | `localhost` | Bind interface |
| `SERVER_PORT` | `-p`, `--port` | `4321` | Listening port (`1`–`65535`) |
| `SERVER_SHUTDOWN_TIMEOUT` | `--shutdown-timeout` | `10s` | Graceful HTTP/game shutdown timeout |
| `SERVER_CORS_ALLOWED_ORIGINS` | `--cors` | *(empty)* | Comma-separated or repeated allowed origins for CORS & WS |
| `SERVER_API_ENDPOINT` | `--api-endpoint` | `/api` | HTTP API base path |
| `SERVER_WEBSOCKET_ENDPOINT` | `--ws-endpoint` | `/ws` | WebSocket endpoint path |
| `SERVER_WS_AUTH_TIMEOUT` | `--ws-auth-timeout` | `5s` | WebSocket authentication handshake deadline |
| `SERVER_READ_HEADER_TIMEOUT` | `--read-header-timeout` | `5s` | HTTP read header timeout |
| `SERVER_IDLE_TIMEOUT` | `--idle-timeout` | `60s` | HTTP keep-alive idle timeout |
| `SERVER_WS_WRITE_TIMEOUT` | `--ws-write-timeout` | `5s` | WebSocket per-frame write timeout |
| `SERVER_WS_SEND_BUFFER_SIZE` | `--ws-send-buffer` | `64` | Reliable outbound buffer size per WebSocket client |
| `GAME_TICK_RATE_HZ` | `--tick-rate` | `20` | Simulation tick rate in Hz |
| `GAME_DATA_DIR` | `--data-dir` | `data` | Path to shared data directory (also checks `../data` from `server/`) |
| `GAME_DEFAULT_STAGE` | `--default-stage` | `town_square` | Default stage slug or UUID |
| `GAME_INBOX_BUFFER_SIZE` | `--game-inbox-buffer` | `256` | Max queued gameplay tasks waiting for the next tick (`config.go` help still calls this channel capacity) |
| `GAME_TICK_LAG_WARN_PERCENT` | `--tick-lag-warn-percent` | `0.5` | Fraction of tick duration before logging lag warnings `(0, 1]` |

*Note:* `network.Options.MaxConnections` (`512`), `game.Options.MaxSessionInboxSize` (`16`), and `game.Options.LifecycleInboxSize` (`1024`) currently use module `Options` defaults when wired in `cmd/server/main.go` and do not yet have `.env`/CLI flags.

## Data-Driven Stages & Archetypes

World content lives in `../data/`:

- `data/archetypes.json` — reusable entity templates (`id`, `name`, `kind`, `category`, default `components` keyed by `ComponentName()`).
- `data/stages/*.json` — stage definitions (`id`, `slug`, `name`, `width`, `height`, `spawn_points`, `entities` with optional `archetype_id`, `parent_id`, and per-instance `components` overrides).
- Rotations are stored as intrinsic `'XYZ'` Euler angles in degrees (matching Three.js) and converted to `Quat` on load.
- JSON parsing uses `DisallowUnknownFields()` and validates UUIDs, entity kinds, component payloads, and parent hierarchy cycles at startup.

## Checks, Makefile & CI

From the repository root, the [`Makefile`](../Makefile) provides standard server tasks:

```bash
make server-check          # server-fmt + server-vet + server-test
make server-fmt            # verify gofmt formatting
make server-vet            # run go vet ./...
make server-lint           # run golangci-lint (falls back to go vet if not installed)
make server-test           # run go test -race -count=1 ./...
make server-test-arch      # run TestArchitectureBoundaries import-boundary check
make server-validate-data  # run TestDataIntegrity against ../data/ catalogs and stages
make server-run            # run go run ./cmd/server
```

Pull requests and pushes touching `server/` or `data/` run these checks in [`.github/workflows/server-ci.yml`](../.github/workflows/server-ci.yml).

## Adding a Gameplay Feature

See the detailed step-by-step recipe in [docs/SERVER_ARCHITECTURE.md](../docs/SERVER_ARCHITECTURE.md#7-contributor-recipe-adding-a-new-player-action). In short:

1. Add wire actions/payloads in `internal/protocol/` (`payloads_*.go`, mirrored in `client/src/lib/protocol/` + `docs/NETWORK_PROTOCOL.md`) plus domain request/fact structs in `internal/game/events/`.
2. Define any new ECS components/stage events in `internal/game/stage/` (`components_*.go`) and register data-loaded components in `internal/game/stage/loader*.go`.
3. Implement gameplay behavior in `internal/game/systems/{world,combat,npc,items}/` (operating on `*stage.Stage`, emitting domain events onto `s.Events`).
4. Subscribe in `Game.subscribeLocked()`, dispatch in `internal/game/router.go` / `handler_*.go`, expose client-visible state in `internal/game/snapshot.go`, and translate wire JSON in `internal/network/adapter.go` / `adapter_*.go`.
