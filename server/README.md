# Freelands — Game Server

Authoritative, server-driven multiplayer simulation written in Go.

## Project Structure

```text
server/
├── cmd/server/main.go             # Composition root
├── internal/
│   ├── command/                   # Generic 1-to-1 Command, Queue, and Dispatcher
│   ├── config/                    # .env + env + CLI config loading and validation
│   ├── ecs/                       # Component, Store, Query, System, and Schedule (DAG)
│   ├── event/                     # Generic 1-to-many domain Event Dispatcher
│   ├── game/
│   │   ├── client.go              # Unified connection/session state + Reliable/Snapshots queues
│   │   ├── commands.go            # Typed World/Stage commands and wire actionRoutes
│   │   ├── events.go              # Past-tense domain fact & error events
│   │   ├── game_components.go     # Gameplay ECS components (ComponentName + JSON tags)
│   │   ├── game_entities.go       # EntityKind definitions
│   │   ├── player.go              # Player identity and avatar link
│   │   ├── stage.go               # Stage state, spawn points, hierarchy, interaction checks
│   │   ├── stage_loader.go        # Strict JSON loader for ../data/archetypes.json & stages/*.json
│   │   ├── transform.go           # Vec3, Quat (Euler XYZ degrees), and Transform
│   │   ├── world.go               # Single-goroutine simulation hub and tick loop
│   │   ├── world_lifecycle.go     # Handshake, stage load/transitions, chat, disconnect
│   │   ├── world_network.go       # Protocol dispatch, event responses, snapshot broadcasts
│   │   └── systems/               # Isolated feature systems (Movement, Door, Dialogue)
│   ├── logger/                    # slog configuration and HTTP logging middleware
│   ├── protocol/                  # WebSocket envelope, actions, CSNN errors, payloads
│   ├── server/                    # HTTP server, CORS middleware, /api/health, shutdown
│   └── ws/                        # WebSocket read/write pumps and origin validation
├── .air.toml                      # Live-reload config watching server/ and ../data/
└── go.mod
```

## Architecture

- **Single-goroutine actor loop:** WebSocket `readPump` goroutines enqueue messages/connects/disconnects onto `World.inbox` (`chan func()`). Only `World.Run` reads/mutates stages, ECS stores, and clients — keeping gameplay systems lock-free.
- **Data + Intent + Fact separation:**
  - **ECS (`internal/ecs`):** Entity IDs (`uuid.UUID`) + typed component pools + composable `Query` filters.
  - **Commands (`internal/command`):** Imperative actions routed 1-to-1 to a single handler. World lifecycle commands dispatch immediately; stage gameplay commands queue into `commandQueue` and flush once per tick.
  - **Events (`internal/event`):** Past-tense domain facts emitted after state mutations and delivered 1-to-many on `Flush()` (e.g., translating `DoorLockedEvent` or `StageTransitionEvent` into network responses/transitions).
- **Capabilities-based Systems:** `World.AddSystem` inspects each system for `Tick` (`ecs.System[*Stage]`), `RegisterCommands`, and/or `RegisterEvents` without forcing no-op `Tick` implementations.

### Simulation Tick (`World.Step`)

Each tick (`GAME_TICK_RATE_HZ`, default `20 Hz`):

1. **`drainInbox()`** — runs queued connect/disconnect/message closures (World commands execute immediately; Stage commands enqueue onto `commandQueue`).
2. **`commands.Flush()`** — drains `commandQueue` once and runs Stage command handlers (`ProtocolError` automatically emits `ActionErrorEvent`).
3. **`systems.Tick()`** — runs tickable ECS systems on each active stage (e.g. `MovementSystem`).
4. **`events.Flush()`** — delivers buffered domain events to subscribers.
5. **`broadcastSnapshots()`** — encodes active stage snapshots onto each player's 1-slot latest-wins `Snapshots` channel.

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

HTTP endpoints:

- `GET /api/health` — JSON health and uptime check
- `GET /ws` — WebSocket gameplay endpoint

## Configuration

Loaded in precedence order: defaults < `.env` / `server/.env` < environment variables < CLI flags.

| Env Variable | CLI Flag | Default | Description |
|---|---|---|---|
| `APP_ENV` | `--env` | `development` | `development`, `staging`, or `production` (rejects wildcard `*` CORS in `production`) |
| `APP_DEBUG` | `--debug` | `false` | Enables debug diagnostics (including slog source locations) |
| `LOG_LEVEL` | `--log-level` | `info` | `debug`, `info`, `warn`, or `error` (`server/.env` sets `debug`) |
| `LOG_FORMAT` | `--log-format` | `text` | `text` or `json` |
| `SERVER_HOST` | `-H`, `--host` | `localhost` | Bind interface |
| `SERVER_PORT` | `-p`, `--port` | `4321` | Listening port (`1`–`65535`) |
| `SERVER_SHUTDOWN_TIMEOUT` | `--shutdown-timeout` | `10s` | Graceful HTTP shutdown timeout |
| `SERVER_CORS_ALLOWED_ORIGINS` | `--cors` | *(empty)* | Comma-separated or repeated allowed origins for CORS & WS |
| `GAME_TICK_RATE_HZ` | `--tick-rate` | `20` | World simulation tick rate in Hz |
| `GAME_DATA_DIR` | `--data-dir` | `data` | Path to shared data directory (also checks `../data` when run from `server/`) |
| `GAME_DEFAULT_STAGE` | `--default-stage` | `town_square` | Default stage slug or UUID |

## Data-Driven Stages & Archetypes

World content lives in `../data/`:

- `data/archetypes.json` — reusable entity templates (`id`, `name`, `kind`, `category`, default `components` keyed by `ComponentName()`).
- `data/stages/*.json` — stage definitions (`id`, `slug`, `name`, `width`, `height`, `spawn_points`, `entities` with optional `archetype_id`, `parent_id`, and per-instance `components` overrides).
- Rotations are stored as intrinsic `'XYZ'` Euler angles in degrees (matching Three.js) and converted to `Quat` on load.
- JSON parsing uses `DisallowUnknownFields()` and validates UUIDs, entity kinds, component payloads, and parent hierarchy cycles at startup.

## Adding a Gameplay Feature

1. Add any new ECS component (with `ComponentName() string` and `json` tags) in `internal/game/game_components.go` and register it in `internal/game/stage_loader.go`.
2. Add the wire action constant in `internal/protocol/actions.go`, its command + `actionRoutes` decoder in `internal/game/commands.go`, and its result event in `internal/game/events.go`.
3. Create a system in `internal/game/systems/` implementing `Name()` + `RegisterCommands` (and `Tick` / `RegisterEvents` as needed) and register it via `world.AddSystem(...)` in `cmd/server/main.go`.
4. Subscribe to the result event in `internal/game/world_network.go` (and expose any client-visible fields in `buildEntitySnapshot`).
