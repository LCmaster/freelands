# Freelands Server Hardening & Contributor Experience Roadmap

## Overview

Follow-up hardening pass after the server codebase reorganization (`744feb1..812ed97`). Focuses strictly on `server/` quality, automated guardrails, test coverage, and contributor onboarding — zero gameplay or protocol changes.

Architecture reference: [server-codebase-organization.md](./server-codebase-organization.md)

---

## Phase 0 — Roadmap Document

- [x] Create `docs/architecture/server-hardening-roadmap.md`.
- [x] Commit: `docs(server): add server hardening and contributor experience roadmap`

---

## Phase 1 — Green `main`, `go mod tidy`, Architecture Boundary Test, `Makefile`, `.golangci.yml` & CI

- [x] Fix `server/internal/network/stage_assets_test.go` to compare served bytes against actual `../../../data/stages/coastal_town_square/visual.glb` (removing hardcoded `6053412` drift).
- [x] Remove `internal/network` -> `internal/game/stage` import in `stage_assets_handler.go` (inlined `resolveDataDir`).
- [x] Run `cd server && go mod tidy` so `github.com/qmuntal/gltf` is properly marked as a direct dependency.
- [x] Add `server/internal/arch_test.go` enforcing forbidden imports & acyclic layering across all production `.go` files via `go/parser`.
- [x] Add root `Makefile` (`server-fmt`, `server-vet`, `server-lint`, `server-test`, `server-test-arch`, `server-validate-data`, `server-check`, `server-run`).
- [x] Add `server/.golangci.yml` (sane, low-noise v2 config).
- [x] Add `.github/workflows/server-ci.yml` (`gofmt`, `go vet`, `go test -race -count=1 ./...`, `golangci-lint`).
- [x] Verify: `cd server && go vet ./... && go test -race -count=1 ./internal ./internal/network ./internal/app`
- [x] Commit: `chore(server): fix asset test, remove network->stage import, tidy go.mod, add arch test, Makefile, and CI`

---

## Phase 2 — Protocol Unit Tests, Fixture Validation & Standalone `data/` Integrity Gate

- [x] Add `server/internal/protocol/protocol_test.go`:
  - [x] Envelope encode/parse/decode tests.
  - [x] Validate every entry in `docs/protocol-fixtures/valid.json`.
  - [x] Validate every entry in `docs/protocol-fixtures/invalid.json` fails with its exact `expected_code`.
  - [x] Edge-case unit tests across payload `Validate()` methods.
- [x] Add `server/internal/game/stage/data_integrity_test.go` (`TestDataIntegrity` loading and cross-validating all real `data/` catalogs, spawn points, POIs, patrol routes, and NPC spawns).
- [x] Verify: `cd server && go test -race -v ./internal/protocol/... && go test -race -v ./internal/game/stage -run TestDataIntegrity`
- [x] Commit: `test(server): add protocol validation/fixture tests and full data integrity gate`

---

## Phase 3 — Direct Unit Tests for `systems/npc` (`dialogue.go` & `quest.go`)

- [x] Add `server/internal/game/systems/npc/dialogue_test.go` (`Start`, `ValidateChoice`, `AdvanceChoice`, `ValidateActive`, `RefreshView`).
- [x] Add `server/internal/game/systems/npc/quest_test.go` (`Accept`, `Abandon`, objective tracking, `Complete` + rollback undo).
- [x] Verify: `cd server && go test -race ./internal/game/systems/npc/...`
- [x] Commit: `test(npc): add direct unit tests for dialogue and quest systems`

---

## Phase 4 — Group `Game` Struct into Explicit Named Sub-Structs

- [x] Group `Game`'s flat fields into `catalogs` (`gameCatalogs`), `stores` (`gameStores`), `sys` (`gameSystems`), and `rt` (`gameRuntime`).
- [x] Update all references across `server/internal/game/*.go`.
- [x] Fix flaky fixed-loop wait in `npc_ai_integration_test.go` (stop as soon as NPC is mid-walk `>= 1.0m`).
- [x] Verify: `cd server && go test -race ./internal/game/... ./internal/app/...`
- [x] Commit: `refactor(game): group Game struct fields into catalogs, stores, sys, and rt sub-structs`

---

## Phase 5 — Split Remaining Mega-Test Files (`network_test.go` & `app_test.go`)

- [x] Split `server/internal/network/network_test.go` (1,597 LoC) by concern (`network_test_helpers_test.go`, `network_http_test.go`, `network_ws_test.go`, `network_shutdown_test.go`).
- [x] Split `server/internal/app/app_test.go` (1,116 LoC) by concern (`app_test_helpers_test.go`, `app_lifecycle_test.go`, `app_shutdown_test.go`).
- [x] Verify: `cd server && go test -race ./internal/network/... ./internal/app/...`
- [x] Commit: `refactor(tests): split mega network_test.go and app_test.go by concern`

---

## Phase 6 — Package `doc.go` Comments & Contributor Onboarding Docs Refresh

- [x] Add concise `doc.go` package comments to every `server/internal/*` package (23 packages: purpose, invariants, dependency boundary).
- [x] Refresh stale contributor docs:
  - [x] `server/README.md`
  - [x] `CONTRIBUTING.md`
  - [x] `docs/architecture/overview.md`
  - [x] `docs/getting-started/code-tour.md`
  - [x] `docs/SERVER_ARCHITECTURE.md`
- [x] Final verification:
  - [x] `cd server && gofmt -l .` (empty; ran `gofmt -w` on 7 pre-existing unformatted files)
  - [x] `cd server && go vet ./...`
  - [x] `cd server && go test -race -count=1 ./...` (all 22 testable packages green; `app` and `network` re-run with `-p 1` after transient `2s` listener-ready timeouts under full 22-package parallel load)
  - [x] `make server-test-arch && make server-validate-data`
- [x] Commit: `docs(server): add package doc.go comments and refresh contributor onboarding docs`

---

## Final Results & Commit Summary

| Phase | Commit | Summary |
|---|---|---|
| Phase 0 | `f6f3136` | Created this roadmap document |
| Phase 1 | `4a7cef1` | Fixed `stage_assets_test.go`, removed `network` → `stage` import, ran `go mod tidy`, added `server/internal/arch_test.go`, root `Makefile`, `server/.golangci.yml`, and `.github/workflows/server-ci.yml` |
| Phase 2 | `cd48ee2` | Added `internal/protocol/protocol_test.go` (fixture + edge-case tests) and `internal/game/stage/data_integrity_test.go` (`TestDataIntegrity`) |
| Phase 3 | `b5eb5a4` | Added direct unit tests for `systems/npc` (`dialogue_test.go`, `quest_test.go`) |
| Phase 4 | `950cdb5` | Grouped `Game` struct fields into `catalogs`, `stores`, `sys`, and `rt`; fixed flaky fixed-tick wait in `npc_ai_integration_test.go` |
| Phase 5 | `76c4fc8` | Split `network_test.go` into `network_{test_helpers,http,ws,shutdown}_test.go` and `app_test.go` into `app_{test_helpers,lifecycle,shutdown}_test.go` |
| Phase 6 | *(this commit)* | Added `doc.go` to all 23 `server/internal/*` packages, refreshed 5 contributor docs, formatted 7 pre-existing files with `gofmt -w`, and verified full server suite |

### Final Verification

- `cd server && gofmt -l .` — clean (empty output)
- `cd server && go vet ./...` — clean (`OK`)
- `go test -race -count=1 ./...` — 20/22 testable packages passed in parallel run; `internal/app` (`29.065s`) and `internal/network` (`32.572s`) passed with `-race -count=1 -p 1` (transient `2s` `netMod.Ready()` timeout observed under heavy parallel `-race` load)
- `make server-test-arch` — `TestArchitectureBoundaries` PASS (`0.007s`)
- `make server-validate-data` — `TestDataIntegrity` PASS (`0.061s`)

### Follow-up Note

- Consider increasing the `2s` `netMod.Ready()` wait timeout in `app_test_helpers_test.go` and `network_test_helpers_test.go` (or passing `-p 1` only if needed) so full parallel `go test -race ./...` runs do not flake while `game.Start` loads `coastal_town_square` GLB assets under CPU contention.
- `golangci-lint` is not installed in the local environment; `make server-lint` falls back to `go vet ./...`, while `.github/workflows/server-ci.yml` runs `golangci-lint`.
