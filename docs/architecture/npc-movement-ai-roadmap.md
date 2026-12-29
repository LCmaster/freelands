# Freelands — NPC Movement AI System Roadmap

## Overview

This roadmap tracks the end-to-end implementation of Freelands' **NPC Movement AI System**: bringing towns and settlements to life with patrol routes, tagged Points of Interest (POIs), calm ambient roaming, soft slot reservation, and interaction pausing — all authored directly inside `stage.json` without `ai.json` sidecars, Blender marker authoring, or new client WebSocket protocol messages.

### Core Architecture Decisions

- **Authoring & Storage:** `points_of_interest` and `patrol_routes` live directly inside `stage.json` (map-keyed like `spawn_points`, reusing `stage.Duration`).
- **Stage-Load Auto-Snap & Fail-Fast Validation:** POIs and patrol stops auto-snap onto the nearest walkable, collider-clear `NavGrid` cell within `1.0 m` horizontal distance. Stage load fails fast if no walkable cell exists within tolerance, if a patrol route or NPC references an unknown `poi_id` / `route_id` / unmatched `allowed_tags`, or if a moving routine lacks `MovementComponent` with `Speed > 0`.
- **Dedicated ECS System:** `systems.NPCRoutine` (`"npc_routine"`) operates on `(NPCRoutineComponent, Transform, MovementComponent)` excluding `(DeathComponent, AttackComponent)`, feeding the existing `NavGrid` + `Movement` system. Creature combat AI (`systems/ai.go`) stays completely untouched.
- **Crowding Without Heavy Steering:** Soft POI slot reservation (`capacity` + deterministic radial `scatter_radius`, pre-validated walkable and collider-clear) keeps NPCs naturally spaced without real-time RVO/ORCA steering.
- **Interaction Pausing:**
  - Dialogue uses exact ref-counted locks (`AcquireDialogueLock` / `ReleaseDialogueLock`) tied to `sess.activeDialogue` lifecycle (with short timed lock for terminal one-line dialogues).
  - Merchant uses a `12 s` timed lock (`RefreshTimedLock`) refreshed on `Open` / `Buy` / `Sell`, cleared early if the player moves `> 4.5 m` XZ or `> 2.0 m` Y away, or disconnects/leaves stage.
  - NPC rotates to face the speaker (`tr.LookAt`) and waits `PauseGrace` (`2 s` default) after the last lock clears before resuming.
- **Empty Stages & Failure Safety:** Empty stages sleep automatically via `Stage.IsActive()`. Unreachable destinations and stalls (`< 0.05 m` over `3 s`) release slots, apply a `3 s` `RetryAfter` cooldown, and fall back without teleporting.
- **Client Scope:** Minimal visual polish adding distinct role colors in `client/src/lib/game/entity-visuals.ts`. No new WebSocket events.

---

## Phase 0 — Roadmap Document

- [x] Create `docs/architecture/npc-movement-ai-roadmap.md` with phased deliverables and verification plan.
- [x] Commit: `docs(ai): add NPC movement AI system roadmap`

---

## Phase 1 — Stage AI Schema, `AIWorld`, Auto-Snap & Components

- [x] Add `server/internal/game/stage/ai_world.go`:
  - [x] `PointOfInterestDef`, `PatrolStopDef`, `PatrolRouteDef` (strict JSON decoding, reusing `Duration`).
  - [x] `PointOfInterest`, `PatrolStop`, `PatrolRoute`, `AIWorld`.
  - [x] `BuildAIWorld(...)` with `<= 1.0 m` `NavGrid` auto-snap and deterministic walkable/collider-clear `Slots`.
  - [x] `ReservePOI`, `ReleasePOI`, `ReleaseAllPOIs`, `POIsMatchingTags`, `RandomWalkableNear`.
- [x] Update `server/internal/game/stage/components.go`:
  - [x] `NPCRoutineComponent` (`"npc_routine"`, modes: `patrol`, `poi_roam`, `local_shift`, `anchored`, runtime state + stall tracking).
  - [x] `NPCInteractionLockComponent` (`"npc_interaction_lock"`, runtime-only ref-counted dialogue locks + timed merchant locks).
- [x] Update `server/internal/game/stage/stage.go` (`AI *AIWorld`).
- [x] Update `server/internal/game/stage/loader.go`:
  - [x] `StageFile.PointsOfInterest` and `StageFile.PatrolRoutes`.
  - [x] Register `NPCRoutineComponent` in `newComponentRegistry()`.
  - [x] Call `BuildAIWorld(...)` after `BuildNavGrid(...)`.
  - [x] Add fail-fast `validateNPCRoutines(stage)` after entity spawning.
- [x] Add `server/internal/game/stage/ai_world_test.go` covering parsing, auto-snap, rejection cases, capacity, and non-overlapping slots.
- [x] Verify: `cd server && go test -race ./internal/game/stage/...`
- [x] Commit: `feat(stage): add stage.json POI/patrol AIWorld, auto-snap, and NPCRoutineComponent`

---

## Phase 2 — Dedicated `systems.NPCRoutine` Engine & Unit Tests

- [x] Add `server/internal/game/systems/npc_ai.go`:
  - [x] `NewNPCRoutine(movement *Movement)`, `Name() == "npc_routine"`, `Tick(s, dt)`.
  - [x] Priority pipeline: home capture → lock pruning/pause/lookAt/grace → moving arrival/stall guard → dwell/idle decision.
  - [x] All 4 modes: `patrol` (`loop` / `ping_pong`), `poi_roam` (tagged POIs, capacity, `LastPOI` avoidance), `local_shift` (POIs or `RandomWalkableNear`), `anchored`.
  - [x] Lock API: `AcquireDialogueLock`, `ReleaseDialogueLock`, `RefreshTimedLock`, `ReleaseAllForPlayer`.
- [x] Add `server/internal/game/systems/npc_ai_test.go` covering all modes, loop/ping_pong, POI capacity/LastPOI, dialogue ref-count locks, merchant timed locks + out-of-range clearing, stall recovery, `RetryAfter` cooldown, and empty-stage sleep.
- [x] Verify: `cd server && go test -race ./internal/game/systems/...`
- [x] Commit: `feat(ai): implement dedicated NPCRoutine system with POI slots and interaction pausing`

---

## Phase 3 — Wire `NPCRoutine` & Interaction Locks into `game.go` / `router.go`

- [x] Wire `npcRoutineSys` in `server/internal/game/game.go` right before `movementSys` in `g.tickSystems`.
- [x] Call `g.npcRoutineSys.ReleaseAllForPlayer(s, departedID)` in `cleanupCombatForDepartedPlayer`.
- [x] Hook interaction locks in `server/internal/game/router.go`:
  - [x] Dialogue start (`AcquireDialogueLock`, or `RefreshTimedLock` for terminal one-shot dialogues).
  - [x] Dialogue close/interrupt/out-of-range/invalid (`ReleaseDialogueLock` in `closeActiveDialogue`).
  - [x] Dialogue refresh terminal (`ReleaseDialogueLock` in `refreshActiveDialogue`).
  - [x] Dialogue choice ended (`ReleaseDialogueLock` in `handleDialogueChoose`).
  - [x] Merchant `Open` / `Buy` / `Sell` (`RefreshTimedLock(..., 12*time.Second)`).
- [x] Add `server/internal/game/npc_ai_integration_test.go`.
- [x] Verify: `cd server && go test -race ./...`
- [x] Commit: `feat(game): wire NPCRoutine ticks and dialogue/merchant interaction locks`

---

## Phase 4 — Town Archetypes & Populated `coastal_town_square/stage.json`

- [x] Create `data/archetypes/characters/humanoids/townsfolk.json` (`town_civilian`, `town_traveler`, `town_craftsman`, `market_merchant`, `town_scholar`, calm walking speeds `1.5–2.0 m/s`, no fake dialogue IDs).
- [x] Update `data/stages/coastal_town_square/stage.json`:
  - [x] Add ~16 `points_of_interest` across all 4 tiers (`-0.4`, `0.0`, `3.0`, `6.0 m`).
  - [x] Add 4 `patrol_routes` (`guard_harbor_plaza`, `guard_market_east_gate`, `civilian_plaza_market_loop`, `scholar_terrace_study`).
  - [x] Preserve all 9 original entities & UUIDs (`...0002`–`...0010`), giving `Town Guard` (`...0004`) and `Town Informant` (`...0010`) movement/routines.
  - [x] Add 10 new living NPCs (`...0011`–`...0020`).
- [x] Update `server/internal/game/stage/coastal_stage_contract_test.go` and `server/internal/game/stage/traversal_test.go`:
  - [x] Preserve strict checks on all 9 original entities + assert the 10 new NPCs (19 total).
  - [x] Add `TestCoastalTownSquareAIWorldAndReachability` verifying every POI, every patrol stop, every consecutive route leg, and every NPC spawn is walkable and reachable.
- [x] Verify: `cd server && go test -race ./internal/game/...`
- [x] Commit: `feat(stage): populate coastal_town_square with POIs, patrol routes, and living NPC cast`

---

## Phase 5 — Minimal Client Role Colors & Final Verification

- [x] Update `client/src/lib/game/entity-visuals.ts` with distinct role colors for Guard, Merchant, Scholar, Craftsman, Traveler, and Civilian (preserving fallback `#d97706` / `#fbbf24`).
- [x] Update `client/src/lib/game/entity-visuals.spec.ts` with unit tests for all new roles.
- [x] Verify client tests: `cd client && pnpm exec vitest run src/lib/game/entity-visuals.spec.ts`
- [x] Verify server tests: `cd server && go test -race ./internal/game/...`
- [x] Finalize this roadmap with commit list and verification results.
- [x] Commit: `feat(client): add role-distinct NPC colors and finalize NPC AI roadmap`

---

## Implementation Summary & Verification Results

### Commits

1. `0243ac9` — `docs(ai): add NPC movement AI system roadmap`
2. `6ef3441` — `feat(stage): add stage.json POI/patrol AIWorld, auto-snap, and NPCRoutineComponent`
3. `2a4bf28` — `feat(ai): implement dedicated NPCRoutine system with POI slots and interaction pausing`
4. `c32e7fb` — `feat(game): wire NPCRoutine ticks and dialogue/merchant interaction locks`
5. `94873a8` — `feat(stage): populate coastal_town_square with POIs, patrol routes, and living NPC cast`
6. *(this commit)* — `feat(client): add role-distinct NPC colors and finalize NPC AI roadmap`

### Verification Results

- `cd server && go test -race ./internal/game/...` — **PASS** (`internal/game` 50.407s, `internal/game/stage` 19.718s, `internal/game/systems` 11.684s).
  - Covers `AIWorld` auto-snap, validation errors, slot reservation, all 4 `NPCRoutine` modes, ref-counted dialogue locks, merchant timed locks + out-of-range early clear, stall recovery, disconnect lock release, empty-stage sleep, and Coastal Town reachability across all 16 POIs, 4 multi-tier patrol routes, and all 12 NPC spawns.
- `cd client && pnpm exec vitest run src/lib/game/entity-visuals.spec.ts` — **PASS** (`7/7` tests in 204ms).
- `cd server && go test -race ./...` — all packages passed except pre-existing unrelated failure in `server/internal/network/stage_assets_test.go:34` (`expected 6053412 bytes, got 5853788` for untouched `visual.glb`). Left untouched intentionally as outside NPC AI scope.
