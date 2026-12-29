# Freelands Server Reorganization Roadmap

## Overview

This roadmap breaks the reorganization of `server/internal/` (26,031 non-test LoC) into 8 strictly behavior-preserving phases. Each phase leaves the repository compiling and green under `go test -race`, and ends with its own focused commit.

Architecture reference: [server-codebase-organization.md](./server-codebase-organization.md)

### Baseline Snapshot (Biggest Files Before Refactor)

| File | Non-Test LoC | Target After Refactor |
|---|---:|---|
| `internal/game/router.go` | 1,274 | Thin facade + `router_context.go` + 7 `handler_*.go` |
| `internal/game/game.go` | 1,222 | `game.go` + `runtime.go` + `subscriptions.go` + `proficiency.go` + `tick_sync.go` |
| `internal/network/game_adapter.go` | 1,031 | `adapter.go` + 7 `adapter_*.go` |
| `internal/game/stage/stage.go` | 888 | `stage.go` + `stage_spawns.go` + `stage_entities.go` + `stage_players.go` + `stage_interactables.go` |
| `internal/game/stage/loader.go` | 729 | `loader.go` + `loader_archetypes.go` + `loader_stage.go` + `loader_validation.go` |
| `internal/protocol/payloads.go` | 723 | 7 `payloads_*.go` |
| `internal/game/events/events.go` | 717 | `events.go` + 7 `<domain>.go` |
| `internal/game/stage/components.go` | 370 | 6 `components_*.go` + `components_registry.go` |
| `internal/network/network.go` | 497 | `network.go` + `routes.go` + `lifecycle.go` |
| `internal/game/game_test.go` | 2,561 | 6 domain-aligned test files |
| `internal/network/adapter_test.go` | 932 | Domain-aligned `adapter_*_test.go` |
| `internal/game/stage/stage_test.go` | 925 | Domain-aligned stage test files |

> **Pre-existing baseline note:** `server/internal/network/stage_assets_test.go:34` currently fails on an unrelated `visual.glb` byte-size mismatch (`expected 6053412 bytes, got 5853788`). Do not modify that test during reorganization unless requested separately.

### Refactoring Rules

- Strictly behavior-preserving: zero gameplay, protocol, or wire-format changes.
- Direct package imports: no permanent alias shims in `stage/` after extracting `ecs/` and `spatial/`.
- Commit after every green phase; never stage unrelated untracked files (e.g. `docs/kitbash/`).

---

## Phase 0 — Documentation & Baseline

- [x] Audit `server/` file sizes, package graph, cross-system dependencies, and `stage.*` call sites (~1,360 refs).
- [x] Write `docs/architecture/server-codebase-organization.md`.
- [x] Write `docs/architecture/server-reorganization-roadmap.md`.
- [x] User sign-off before starting Phase 1.
- [x] Commit: `docs(server): add codebase organization guide and reorganization roadmap`

---

## Phase 1 — Mirror Boundary Splits (`protocol/` & `game/events/`)

Pure same-package file splits with zero import churn, establishing the uniform domain naming across the wire and internal event boundaries.

- [x] Split `server/internal/protocol/payloads.go` (723 LoC) into:
  - [x] `payloads_stage.go`
  - [x] `payloads_combat.go`
  - [x] `payloads_dialogue.go`
  - [x] `payloads_inventory.go`
  - [x] `payloads_merchant.go`
  - [x] `payloads_progression.go`
  - [x] `payloads_quest.go`
- [x] Split `server/internal/game/events/events.go` (717 LoC) into:
  - [x] `events.go` (shared types, rejection codes)
  - [x] `stage.go`
  - [x] `combat.go`
  - [x] `dialogue.go`
  - [x] `inventory.go`
  - [x] `merchant.go`
  - [x] `progression.go`
  - [x] `quest.go`
- [x] Verify: `cd server && go test -race ./internal/protocol/... ./internal/game/... ./internal/app/...`
- [x] Commit: `refactor(protocol,events): split payloads and game events by feature domain`

---

## Phase 2 — Extract `internal/game/ecs` + Direct Migration

Extract the pure, zero-dependency ECS foundation into `server/internal/game/ecs` and migrate all callers directly (no permanent alias shims in `stage/`).

- [x] Create `server/internal/game/ecs/ecs.go` (`EntityID`, `Component`, `Store`, typed pools, `Set`/`Get`/`Has`/`Remove`, `Comp`, `Query`).
- [x] Move ECS unit tests into `server/internal/game/ecs/ecs_test.go`.
- [x] Remove `server/internal/game/stage/ecs.go`.
- [x] Update all references across `server/internal/game/stage/`, `server/internal/game/systems/`, and `server/internal/game/` from `stage.{EntityID,Component,Store,NewStore,Set,Get,Has,Remove,Comp,Query,NewQuery}` to `ecs.*`.
- [x] Verify zero remaining `stage.Get/Set/Has/Remove/NewQuery/Comp/Store/EntityID` references.
- [x] Verify: `cd server && go test -race ./internal/game/... ./internal/app/...`
- [x] Commit: `refactor(ecs): extract internal/game/ecs and migrate callers directly`

---

## Phase 3 — Extract `internal/game/spatial` + Direct Migration

Extract 3D math, transforms, bounds, collision, traversal, and navgrid into `server/internal/game/spatial` (depends only on `ecs` + `gltf`).

- [x] Create `server/internal/game/spatial/`:
  - [x] `vec3.go` (`Vec3` + vector math)
  - [x] `transform.go` (`Quat`, `Transform`, `NewTransform`)
  - [x] `bounds.go` (`Bounds` extracted from `StageBounds`)
  - [x] `errors.go` (`ErrCannotMove`, delegated by `stage.ErrCannotMove`)
  - [x] `collision.go` (moved from `stage/collision.go`)
  - [x] `traversal.go` (moved from `stage/traversal.go`, including `TraversalSeamDef` and `NewFlatTraversalWorld`)
  - [x] `navgrid.go` (moved from `stage/navgrid.go`, with `CellWalkable`/`CellPos`/`NearestWalkableOnSurface`)
- [x] Add standalone unit tests in `server/internal/game/spatial/spatial_test.go` (Coastal Town integration tests `collision_test.go`, `traversal_test.go`, `navgrid_test.go` stay in `stage/` to avoid `spatial -> stage` import cycle).
- [x] Migrate all callers across `server/internal/game/stage/`, `server/internal/game/systems/`, and `server/internal/game/` from `stage.{Vec3,Quat,Transform,NewTransform,StageBounds,CollisionWorld,TraversalWorld,NavGrid,...}` to `spatial.*`.
- [x] Verify: `cd server && go test -race ./internal/game/... ./internal/app/...`
- [x] Commit: `refactor(spatial): extract internal/game/spatial and migrate callers directly`

---

## Phase 4 — Decompose `internal/game/stage/`

Break up the remaining `stage/` god files (`components.go`, `stage.go`, `loader.go`, `stage_test.go`) into cohesive domain files.

- [x] Split `components.go` (370 LoC) into:
  - [x] `components_core.go`
  - [x] `components_combat.go`
  - [x] `components_progression.go`
  - [x] `components_world.go`
  - [x] `components_ai.go`
  - [x] `components_items.go`
  - [x] `components_registry.go` (`newComponentRegistry`, `registerDataComponent`, `applyComponents`)
- [x] Split `stage.go` (888 LoC) into:
  - [x] `stage.go` (struct, `StageID`, `New`, `IsActive`, bounds delegation)
  - [x] `stage_spawns.go` (`SpawnSource`, spawn points, `Populate`)
  - [x] `stage_entities.go` (entity/item/NPC spawning, hierarchy, `WorldTransform`)
  - [x] `stage_players.go` (player add/remove/sync)
  - [x] `stage_interactables.go` (`ResolveInteractable`, door/elevation checks)
- [x] Split `loader.go` (729 LoC) into:
  - [x] `loader.go` (`Catalog`, `LoadCatalog`, `ResolveDataDir`, `Duration`, `decodeStrictJSON`)
  - [x] `loader_archetypes.go` (`loadArchetypes`, `ArchetypeDef`)
  - [x] `loader_stage.go` (`loadStageFile`, `StageFile`)
  - [x] `loader_validation.go` (`ValidateDialogueReferences`, `validateNPCRoutines`, hierarchy cycle checks)
- [x] Split `stage_test.go` (925 LoC) into domain-aligned test files (`stage_entities_test.go`, `stage_players_test.go`, `stage_loader_test.go`).
- [x] Verify: `cd server && go test -race ./internal/game/stage/...`
- [x] Commit: `refactor(stage): split components, stage runtime, loader, and stage tests by domain`

---

## Phase 5 — Partition `internal/game/systems/` into 4 Acyclic Sub-Packages

Organize the 15 simulation systems cleanly with zero circular dependencies (`npc -> world` is the only cross-sub-package edge).

- [x] `server/internal/game/systems/world/`:
  - [x] `movement.go`, `door.go`, `respawn.go` (+ `movement_coastal_test.go`, `respawn_test.go`, `elevation_test.go`)
- [x] `server/internal/game/systems/combat/`:
  - [x] `attack.go`, `damage.go`, `technique.go`, `weapon.go`, `resource_regen.go`, `ai.go` (+ `attack_test.go`, `technique_test.go`, `ai_test.go`, `equipment_combat_test.go`, `progression_combat_test.go`)
- [x] `server/internal/game/systems/npc/`:
  - [x] `npc_ai.go`, `dialogue.go`, `quest.go`, `merchant.go` (+ `npc_ai_test.go`, `merchant_test.go`)
- [x] `server/internal/game/systems/items/`:
  - [x] `loot.go`, `pickup.go`, `consumable.go` (+ `loot_test.go`, `pickup_test.go`, `consumable_test.go`)
- [x] Update imports in `internal/game/` (and promote `Stage.ResolveEntitySurface` into `stage/` so `combat` never imports `world`).
- [x] Verify: `cd server && go test -race ./internal/game/... ./internal/app/...`
- [x] Commit: `refactor(systems): partition systems into world, combat, npc, and items packages`

---

## Phase 6 — Decompose `internal/game/` (`router`, `Game`, `game_test.go`)

Replace the monolithic `router` and `Game` files with focused domain handlers and runtime modules.

- [x] Decompose `router.go` (1,274 LoC):
  - [x] `router_context.go` (`routerContext` + shared helpers: `requireActiveStage`, `stageRecipients`, `reject`, `rejectDomainErr`, `persistOrRollback`, `entityArchetypeID`)
  - [x] `handler_stage.go` (`stageLoaded`, `chat`, `move`, `door.open`/`door.close`)
  - [x] `handler_combat.go` (`target.attack`)
  - [x] `handler_dialogue.go` (`npc.talk`, `dialogue.choose`, `dialogue.close`, lock helpers)
  - [x] `handler_inventory.go` (`item.pickup`, `equip`/`unequip`, `use`, `drop`, `container.open`/`take`)
  - [x] `handler_merchant.go` (`merchant.open`/`buy`/`sell`)
  - [x] `handler_progression.go` (`contemplation.open`, `technique.discover`/`toggle`/`use`, `loadout.update`)
  - [x] `handler_quest.go` (`quest.accept`/`abandon`/`complete`, quest notification helpers)
  - [x] `router.go` (thin facade delegating to domain handlers so existing tests remain intact)
- [x] Decompose `game.go` (1,222 LoC):
  - [x] `game.go` (`Game` struct, `Options`, `New`, `Start`)
  - [x] `runtime.go` (`Run`, `step`, `Stop`/`EmergencyStop`, `failFatal`, `finalizeShutdown`, `enqueue*`, `drain*`)
  - [x] `subscriptions.go` (`subscribeLocked` + stage event wiring)
  - [x] `proficiency.go` (attack, kill, and heal proficiency award logic)
  - [x] `tick_sync.go` (`validateActiveDialogues`, `syncContemplationZones`, `broadcastSnapshots`)
- [x] Split `game_test.go` (2,561 LoC) into:
  - [x] `game_test_helpers_test.go`
  - [x] `game_lifecycle_test.go`
  - [x] `game_combat_test.go`
  - [x] `game_inventory_test.go`
  - [x] `game_merchant_test.go`
  - [x] `game_movement_test.go`
- [x] Verify: `cd server && go test -race ./internal/game/... ./internal/app/...`
- [x] Commit: `refactor(game): split router into domain handlers and decompose Game runtime`

---

## Phase 7 — Decompose `internal/network/` & Refresh Architecture Docs

Finish the full sweep across the transport boundary and update existing package documentation.

- [x] Split `server/internal/network/game_adapter.go` (1,031 LoC) into:
  - [x] `adapter.go` (struct, `Register`, dispatch map/switch)
  - [x] `adapter_stage.go`
  - [x] `adapter_combat.go`
  - [x] `adapter_dialogue.go`
  - [x] `adapter_inventory.go`
  - [x] `adapter_merchant.go`
  - [x] `adapter_progression.go`
  - [x] `adapter_quest.go`
- [x] Split `server/internal/network/network.go` (497 LoC) into:
  - [x] `network.go` (struct, `Options`, `New`)
  - [x] `routes.go` (HTTP mux / middleware wiring)
  - [x] `lifecycle.go` (`Start`, `Stop`, graceful shutdown)
- [x] Split `server/internal/network/adapter_test.go` (932 LoC) into domain-aligned `adapter_*_test.go` files.
- [x] Update `docs/architecture/package-responsibilities.md` to match the final package tree.
- [x] Verify: `cd server && go test -race -run "^Test[^S]|^TestStage[^V]" ./internal/network/...` (leaving pre-existing `stage_assets_test.go:34` drift untouched).
- [x] Commit: `refactor(network): split game adapter and network server by domain and update docs`

---

## Final Results & Before/After Summary

### Commits

1. `744feb1` — `docs(server): add codebase organization guide and reorganization roadmap`
2. `98836f7` — `refactor(protocol,events): split payloads and game events by feature domain`
3. `2ee74e3` — `refactor(ecs): extract internal/game/ecs and migrate callers directly`
4. `62b57a6` — `refactor(spatial): extract internal/game/spatial and migrate callers directly`
5. `0f409ba` — `refactor(stage): split components, stage runtime, loader, and stage tests by domain`
6. `a5647d5` — `refactor(systems): partition systems into world, combat, npc, and items packages`
7. `216bcfa` — `refactor(game): split router into domain handlers and decompose Game runtime`
8. *(this commit)* — `refactor(network): split game adapter and network server by domain and update docs`

### Before vs. After (Largest Non-Test Files)

- **Before:** 7 files >700 LoC (top: `router.go` 1,274, `game.go` 1,222, `game_adapter.go` 1,031, `stage.go` 888, `loader.go` 729, `payloads.go` 723, `events.go` 717) and `game_test.go` at 2,561 LoC.
- **After:** **0 files >600 LoC** across the entire `server/` tree (largest remaining: `systems/npc/npc_ai.go` 597, `progression/knowledge.go` 588, `systems/npc/quest.go` 565, `stage/ai_world.go` 544, `systems/combat/attack.go` 542, `game/runtime.go` 521, `spatial/navgrid.go` 514).

### Verification Results

- `cd server && go test -race ./internal/game/... ./internal/app/...` — **PASS** (`game`, `ecs`, `spatial`, `stage`, `systems/{combat,items,npc,world}`, `app`).
- `cd server && go test -race -run "^Test[^S]|^TestStage[^V]" ./internal/network/...` — **PASS** (33.654s).
- Pre-existing unrelated drift left untouched: `server/internal/network/stage_assets_test.go:34` (`visual.glb` byte-size assertion `6053412` vs `5853788`).
