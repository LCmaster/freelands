# Contributing to Freelands

Thanks for wanting to work on Freelands! This guide keeps things practical: how to run the project locally, where to find the right package for a change, and what checks to run before committing.

---

## 1. Local Setup

### Prerequisites
* **Go `1.27+`** (see [`server/go.mod`](server/go.mod))
* **Node.js + `pnpm`** for [`client/`](client/)
* **Optional:** [`air`](https://github.com/air-verse/air) for live server reload while editing Go or `data/` files

### Running the Server
```bash
cd server
go run ./cmd/server
# Or with live reload:
air
```
Default endpoints: `http://localhost:4321/api` (REST) and `ws://localhost:4321/ws` (WebSocket).

### Running the Client
```bash
cd client
pnpm install
pnpm run dev
```
Open the Vite URL (usually `http://localhost:5173`), enter a username and password, and click **Register** (first time) or **Login**.

---

## 2. Learn the Codebase First

Before changing behavior, take a few minutes to understand how modules fit together:

1. [docs/architecture/overview.md](docs/architecture/overview.md) — high-level map of the server modules and data ownership.
2. [docs/getting-started/code-tour.md](docs/getting-started/code-tour.md) — guided file-by-file reading path starting from `main.go`.
3. [docs/getting-started/go-concepts.md](docs/getting-started/go-concepts.md) — Go idioms used in this repo (`Options`, consumer interfaces, channels, `-race`).
4. [docs/architecture/package-responsibilities.md](docs/architecture/package-responsibilities.md) — *"If I want to build feature X, where should I start?"* lookup table.
5. [docs/architecture/flows.md](docs/architecture/flows.md) — startup, shutdown, connection, and gameplay sequence diagrams.
6. [docs/SERVER_ARCHITECTURE.md](docs/SERVER_ARCHITECTURE.md) — deep reference covering locks, overload rules, and shutdown invariants.
7. [docs/decisions/](docs/decisions/) — Architecture Decision Records explaining key trade-offs.

---

## 3. Working on a Change

* **Understand before editing:** Read the relevant package implementation and its `*_test.go` files first so you know which invariants existing tests protect.
* **Respect module boundaries:**
  * Only `cmd/server/main.go` imports `internal/config`.
  * Keep `internal/protocol` isolated inside `internal/network` (`adapter.go` and `adapter_*.go`) — do not import it from `internal/game`.
  * Keep `internal/game` single-writer: mutate `stages`, `ECS`, and `sessions` only from `Game.Run` / shutdown draining.
  * Follow the package layout (`handler_*.go`, `components_*.go`, `adapter_*.go`, `systems/{world,combat,npc,items}/`), enforced automatically by `server/internal/arch_test.go`.
* **Keep changes small and direct:** Avoid speculative interfaces, generic command frameworks, or extra goroutines unless a concrete requirement demands them.

---

## 4. Checks to Run Before Submitting

### Server (`server/`)
From the repository root via [`Makefile`](Makefile):
```bash
make server-check          # format check + go vet + go test -race -count=1 ./...
make server-test-arch      # import-boundary guard (internal/arch_test.go)
make server-validate-data  # cross-validate data/ catalogs, spawns, and routes
```
Or directly inside `server/`:
```bash
cd server
gofmt -l .
go vet ./...
go test -race -count=1 ./...
```
Always include `-race` when modifying concurrency, networking, inbox queueing, or lifecycle code.

### Client (`client/`)
```bash
cd client
pnpm exec vitest run --project server
pnpm run check
pnpm run lint
```

---

## 5. When to Update Documentation

Update documentation in the same change whenever you change contracts or boundaries:

* **Wire actions, payloads, or error codes:** update `server/internal/protocol/`, `client/src/lib/protocol/index.ts`, and [docs/NETWORK_PROTOCOL.md](docs/NETWORK_PROTOCOL.md).
* **Configuration flags or env vars:** update `server/.env.example` and [server/README.md](server/README.md).
* **Module boundaries, shutdown order, or queue limits:** update the affected page in `docs/architecture/` and [docs/SERVER_ARCHITECTURE.md](docs/SERVER_ARCHITECTURE.md).
* **Non-obvious architectural trade-offs:** add a concise ADR under `docs/decisions/`.
