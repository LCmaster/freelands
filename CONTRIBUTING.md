# Contributing to Freelands

This guide covers how to run checks, find the right package for a change, follow repository boundaries, and wire up new gameplay features.

For full system design, sequence diagrams, concurrency invariants, and distilled design decisions, see [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md).

---

## 1. Local Setup & Checks

### Prerequisites
- **Go `1.27+`** (see [`server/go.mod`](server/go.mod))
- **Node.js + `pnpm`** for [`client/`](client/)
- **Optional:** [`air`](https://github.com/air-verse/air) for live server reload while editing Go or `data/` files

### Server Checks
From the repository root via [`Makefile`](Makefile):
```bash
make server-check          # format check + go vet + go test -race -count=1 ./...
make server-lint           # golangci-lint (falls back to go vet if not installed)
make server-test-arch      # automated import-boundary check (internal/arch_test.go)
make server-validate-data  # cross-validate data/ catalogs, spawns, POIs, and routes
make server-run            # run go run ./cmd/server
```
Or directly inside `server/`:
```bash
cd server
gofmt -l .
go vet ./...
go test -race -count=1 ./...
```
Always include `-race` when touching concurrency, networking, inbox queueing, or lifecycle code.

### Client Checks
```bash
cd client
pnpm run dev                         # Start Vite dev server
pnpm run check                       # SvelteKit sync + svelte-check diagnostics
pnpm run lint                        # Prettier + ESLint checks
pnpm exec vitest run --project server # Run server-environment Vitest unit tests once
pnpm run build                       # Production build
```

Pull requests and pushes touching `server/` or `data/` (including `docs/protocol-fixtures/**`) run server CI via [`.github/workflows/server-ci.yml`](.github/workflows/server-ci.yml).

---

## 2. Where to Start

| Goal | Start Here | Other Touchpoints |
|---|---|---|
| **Add a new player action** | [`server/internal/protocol/actions.go`](server/internal/protocol/actions.go) & [`server/internal/game/events/`](server/internal/game/events/) | `systems/{world,combat,npc,items}/`, `handler_<domain>.go`, [`subscriptions.go`](server/internal/game/subscriptions.go), `adapter_<domain>.go`, [`client/src/lib/protocol/index.ts`](client/src/lib/protocol/index.ts), [docs/NETWORK_PROTOCOL.md](docs/NETWORK_PROTOCOL.md) |
| **Add a new ECS component** | `server/internal/game/stage/components_<domain>.go` | [`components_registry.go`](server/internal/game/stage/components_registry.go) (if JSON-loaded); [`snapshot.go`](server/internal/game/snapshot.go) + `adapter_<domain>.go` (if client-visible) |
| **Edit a stage, NPC, door, or archetype** | [`data/archetypes/`](data/archetypes/) or [`data/stages/`](data/stages/) | Run `make server-validate-data`; IDs use a leading `/` matching their relative path |
| **Change movement, doors, combat, NPCs, or items** | [`server/internal/game/systems/`](server/internal/game/systems/) (`world/`, `combat/`, `npc/`, `items/`) | [`stage_interactables.go`](server/internal/game/stage/stage_interactables.go) for shared interaction rules |
| **Add an HTTP REST endpoint** | [`server/internal/network/routes.go`](server/internal/network/routes.go) | New or existing `*_handler.go` in [`server/internal/network/`](server/internal/network/) |
| **Change login, passwords, or tokens** | [`server/internal/auth/service.go`](server/internal/auth/service.go) | [`server/internal/network/auth.go`](server/internal/network/auth.go) if REST JSON changes |
| **Change character creation, attributes, or persistence** | [`server/internal/character/character.go`](server/internal/character/character.go) | [`character_handler.go`](server/internal/network/character_handler.go), [`server/internal/storage/`](server/internal/storage/), [`stage.go`](server/internal/game/stage/stage.go) |
| **Change WS timeout, send buffers, or connection limit** | [`server/internal/network/ws_handler.go`](server/internal/network/ws_handler.go) or [`client.go`](server/internal/network/client.go) | [`config.go`](server/internal/config/config.go) + [`main.go`](server/cmd/server/main.go) if adding a flag |
| **Change tick rate, inbox limits, or shutdown order** | [`runtime.go`](server/internal/game/runtime.go), [`inbox.go`](server/internal/game/inbox.go), [`app.go`](server/internal/app/app.go) | [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) |
| **Add an env var or CLI flag** | [`server/internal/config/config.go`](server/internal/config/config.go) | [`main.go`](server/cmd/server/main.go), [`server/.env.example`](server/.env.example), [README.md](README.md) |
| **Change client HUD, 3D scene, or Knowledge Atlas** | [`client/src/lib/game/`](client/src/lib/game/) or [`client/src/lib/knowledge/`](client/src/lib/knowledge/) | [`client/src/lib/components/`](client/src/lib/components/), [`client/src/routes/play/+page.svelte`](client/src/routes/play/+page.svelte) |

---

## 3. Rules, Boundaries & File-Size Guardrails

- **Read the relevant implementation and `*_test.go` files first** so you preserve existing invariants.
- **Module boundaries (enforced by [`server/internal/arch_test.go`](server/internal/arch_test.go)):**
  - Only `cmd/server/main.go` imports `internal/config`.
  - Keep `internal/protocol` isolated inside `internal/network` (`adapter.go` and `adapter_*.go`) — never import it from `internal/game`.
  - Keep `internal/game` single-writer: mutate `stages`, `ECS`, and `sessions` only from `Game.Run` / shutdown draining.
  - Follow the uniform domain layout (`payloads_*.go`, `handler_*.go`, `components_*.go`, `adapter_*.go`, `systems/{world,combat,npc,items}/`).
- **File-size guardrails:**
  - Target `150–350 LoC` per non-test Go file (`400 LoC` soft cap; split when `>500 LoC` unless generated or a single cohesive state machine).
  - Domain handlers receive `*routerContext` plus only the specific systems/stores they call — never `*Game`.
  - Split test files along the same domain boundaries when they exceed `~500 LoC`.
- **Keep changes small and direct:** Avoid speculative interfaces, generic frameworks, or extra goroutines without a concrete need.
- **Database migrations are immutable:** Never edit an already-applied SQL file in `server/internal/storage/migrations/`; add a new numbered migration instead (checksums are verified on startup).

---

## 4. Recipe: Adding a New Player Action / Feature

Example: adding `emote.perform` (or a new domain such as `crafting`):

1. **Wire Contract (`internal/protocol/`, `client/src/lib/protocol/index.ts`, `docs/NETWORK_PROTOCOL.md`):**
   - Add `Action*` constant in [`actions.go`](server/internal/protocol/actions.go), payloads in the matching `payloads_*.go`, and any CSNN error code in [`errors.go`](server/internal/protocol/errors.go).
   - Mirror constants/types in [`client/src/lib/protocol/index.ts`](client/src/lib/protocol/index.ts) and update [docs/NETWORK_PROTOCOL.md](docs/NETWORK_PROTOCOL.md) (plus [`docs/protocol-fixtures/`](docs/protocol-fixtures/valid.json) when applicable).
2. **Domain Events (`server/internal/game/events/`):**
   - Add `<Action>Requested` (`SessionID uuid.UUID`, `CorrelationID string`, plus domain inputs) and outbound fact struct(s) (`*Resolved` or `*Broadcast` with `Recipients []uuid.UUID`).
   - If adding a `RejectionCode`, map it in `mapRejectionCode` inside [`server/internal/network/adapter.go`](server/internal/network/adapter.go).
3. **Stage Data / Components / Stage Events (`server/internal/game/stage/` — if needed):**
   - Define new `Component` types in `components_<domain>.go` and register JSON-loaded components in [`components_registry.go`](server/internal/game/stage/components_registry.go).
   - Define intra-game domain events in [`events.go`](server/internal/game/stage/events.go).
4. **Gameplay System (`server/internal/game/systems/{world,combat,npc,items}/`):**
   - Implement pure gameplay logic operating on `*stage.Stage`, emitting deferred facts onto `s.Events`.
5. **Inbox Subscription, Handler & Snapshot (`server/internal/game/`):**
   - Subscribe in `Game.subscribeLocked()` inside [`subscriptions.go`](server/internal/game/subscriptions.go).
   - Add `handle<Action>` in [`router.go`](server/internal/game/router.go) or `handler_<domain>.go`, guarded by `r.requireActiveStage(...)`, dispatching to your system and publishing the domain fact onto `r.bus`.
   - If tick-driven, add the system to `g.sys` in [`game.go`](server/internal/game/game.go). If client-visible, extend `EntityView`, [`snapshot.go`](server/internal/game/snapshot.go), and `encodeEntityView` in [`adapter.go`](server/internal/network/adapter.go).
6. **Protocol Translation (`server/internal/network/adapter.go` / `adapter_<domain>.go`):**
   - Decode the wire payload in `handleInbound` and publish `gameevents.<Action>Requested`.
   - Translate the outbound domain fact in `subscribe` and deliver via `hub.Send` or `hub.SendSnapshot`.
7. **Tests:**
   - Add domain/backpressure tests in `server/internal/game/` (`game_*_test.go`, zero JSON), adapter mapping tests in `server/internal/network/` (`adapter_*_test.go`), end-to-end tests in `server/internal/app/` (`app_*_test.go`), and run `make server-check` + `make server-test-arch`.

---

## 5. When to Update Documentation

Keep documentation minimal and update it in the same change as code:

- **Wire actions, payloads, or error codes:** [docs/NETWORK_PROTOCOL.md](docs/NETWORK_PROTOCOL.md) and [`docs/protocol-fixtures/`](docs/protocol-fixtures/valid.json).
- **Configuration flags, env vars, or controls:** [`server/.env.example`](server/.env.example) and [README.md](README.md).
- **Module boundaries, shutdown order, queue limits, or major design decisions:** [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) (and package `doc.go` comments if a package's boundary changes).
- **Game design rules or balance status:** [docs/GDD.md](docs/GDD.md).
- **Contributor workflows or feature recipe:** [CONTRIBUTING.md](CONTRIBUTING.md).
