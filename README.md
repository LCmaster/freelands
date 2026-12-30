# Freelands

An open-source, 3D isometric fantasy MMORPG built for the web.

Freelands is a shared fantasy world where players are free to explore, fight, craft, trade, discover ancient places, and forge their own adventures. No predefined classes. No predetermined destiny.

## Tech Stack

- **Client:** SvelteKit 3, Svelte 5, TypeScript, Three.js, Tailwind CSS 4
- **Server:** Go (`1.27+`), SQLite (`modernc.org/sqlite`, pure Go)
- **Communication:** HTTP REST (Auth, Discovery, Characters, Progression, Assets) + WebSocket (JSON)

## Project Structure

```text
freelands/
├── client/    # SvelteKit + Three.js 3D web client
├── data/      # Shared JSON catalogs (archetypes, dialogues, items, quests, shops, stages, techniques)
├── docs/      # Consolidated docs (ARCHITECTURE.md, NETWORK_PROTOCOL.md, GDD.md, protocol-fixtures/)
├── server/    # Authoritative Go game server
├── Makefile   # Root server verification & run targets
└── README.md
```

## Running Locally

### Server

```bash
make server-run          # or: cd server && go run ./cmd/server
# Live reload (watches server/ and data/):
cd server && air
```

Default endpoints (under `SERVER_API_ENDPOINT`, default `/api`, and `SERVER_WEBSOCKET_ENDPOINT`, default `/ws`):

- `GET /api/info` — server metadata, protocol version, and endpoint paths
- `GET /api/health` — JSON health and uptime check
- `POST /api/auth/register` — create account (`username`, `password`)
- `POST /api/auth/login` — obtain Bearer session token
- `POST /api/auth/logout` — revoke Bearer token and disconnect active WebSocket
- `GET /api/auth/me` — validate Bearer token and return `{ account_id, username }`
- `GET /api/characters` / `POST /api/characters` — list or create persistent characters
- `GET /api/progression/catalog` — fetch authoritative progression/technique catalog
- `GET /ws` — authenticated WebSocket gameplay endpoint

### Client

```bash
cd client
pnpm install
pnpm run dev
```

Open the Vite URL (usually `http://localhost:5173`), create an account on `/register` (or sign in on `/login`), and click **Enter World** from `/lobby`.

### Client Controls

- **Left-click ground:** Move toward clicked point
- **Left-click interactable:** Interact when in range, or walk into range first
- **Right-click / middle-click drag:** Rotate isometric camera
- **Mouse wheel:** Zoom in / out
- **`E`:** Interact with the nearest in-range interactable
- **`I`:** Toggle Inventory panel
- **`K`:** Toggle Knowledge Atlas
- **`1`–`5`:** Trigger equipped technique slot

## Configuration

### Server (`server/.env.example`)

Loaded in precedence order: defaults < `.env` / `server/.env` < environment variables < CLI flags.

| Env Variable | CLI Flag | Default | Description |
|---|---|---|---|
| `APP_NAME` | `--app-name` | `Freelands` | Display name reported by `/api/info` |
| `APP_ENV` | `--env` | `development` | `development`, `staging`, or `production` (rejects `*` CORS and `memory` DB in `production`) |
| `APP_DEBUG` | `--debug` | `false` | Enables debug diagnostics (including source file/line in logs) |
| `LOG_LEVEL` | `--log-level` | `info` | `debug`, `info`, `warn`, or `error` (`server/.env` sets `debug`) |
| `LOG_FORMAT` | `--log-format` | `text` | `text` or `json` |
| `AUTH_TOKEN_TTL` | `--auth-token-ttl` | `24h` | Session token lifetime |
| `DB_DRIVER` | `--db-driver` | `sqlite` | Storage driver (`sqlite` or `memory`) |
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
| `GAME_INBOX_BUFFER_SIZE` | `--game-inbox-buffer` | `256` | Max queued gameplay tasks waiting for the next tick |
| `GAME_TICK_LAG_WARN_PERCENT` | `--tick-lag-warn-percent` | `0.5` | Fraction of tick duration before logging lag warnings `(0, 1]` |

*Note:* `network.Options.MaxConnections` (`512`), `game.Options.MaxSessionInboxSize` (`16`), and `game.Options.LifecycleInboxSize` (`1024`) currently use module `Options` defaults in `cmd/server/main.go`.

### Client

| Variable | Default | Description |
|---|---|---|
| `PUBLIC_API_URL` | `http://localhost:4321/api` | Game server HTTP API base URL |
| `PUBLIC_WS_URL` | `ws://localhost:4321/ws` | Game server WebSocket URL |

## Documentation

- [Contributing Guide](CONTRIBUTING.md) — checks, "where to start" table, boundaries, and feature recipe
- [Architecture Reference](docs/ARCHITECTURE.md) — server & client architecture, sequence diagrams, concurrency invariants, and key design decisions
- [Network Protocol Specification](docs/NETWORK_PROTOCOL.md) — REST/WS envelopes, actions, payloads, and CSNN error codes
- [Game Design Document](docs/GDD.md) — design pillars, progression, attributes, resources, and open questions

## Credits

3D environments, props, characters, and animations are built from CC0 1.0 kits by **[Quaternius](https://quaternius.com)** (support on [Patreon](https://www.patreon.com/quaternius)). Full pack-by-pack credits, modification notes, and font licenses are listed in [CREDITS.md](CREDITS.md) and [data/credits.json](data/credits.json).

## License

- Source code: [Apache License 2.0](LICENSE)
- Original game assets: [CC0 1.0](https://creativecommons.org/publicdomain/zero/1.0/)
- Third-party assets and fonts: see [CREDITS.md](CREDITS.md) for individual licenses (CC0 1.0, SIL OFL 1.1)

Freelands is a work in progress. Contributions and community involvement are welcome.
