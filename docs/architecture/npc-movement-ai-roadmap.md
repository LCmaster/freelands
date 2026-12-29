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

- [ ] Add `server/internal/game/stage/ai_world.go`:
  - [ ] `PointOfInterestDef`, `PatrolStopDef`, `PatrolRouteDef` (strict JSON decoding, reusing `Duration`).
  - [ ] `PointOfInterest`, `PatrolStop`, `PatrolRoute`, `AIWorld`.
  - [ ] `BuildAIWorld(...)` with `<= 1.0 m` `NavGrid` auto-snap and deterministic walkable/collider-clear `Slots`.
  - [ ] `ReservePOI`, `ReleasePOI`, `ReleaseAllPOIs`, `POIsMatchingTags`, `RandomWalkableNear`.
- [ ] Update `server/internal/game/stage/components.go`:
  - [ ] `NPCRoutineComponent` (`"npc_routine"`, modes: `patrol`, `poi_roam`, `local_shift`, `anchored`, runtime state + stall tracking).
  - [ ] `NPCInteractionLockComponent` (`"npc_interaction_lock"`, runtime-only ref-counted dialogue locks + timed merchant locks).
- [ ] Update `server/internal/game/stage/stage.go` (`AI *AIWorld`).
- [ ] Update `server/internal/game/stage/loader.go`:
  - [ ] `StageFile.PointsOfInterest` and `StageFile.PatrolRoutes`.
  - [ ] Register `NPCRoutineComponent` in `newComponentRegistry()`.
  - [ ] Call `BuildAIWorld(...)` after `BuildNavGrid(...)`.
  - [ ] Add fail-fast `validateNPCRoutines(stage)` after entity spawning.
- [ ] Add `server/internal/game/stage/ai_world_test.go` covering parsing, auto-snap, rejection cases, capacity, and non-overlapping slots.
- [ ] Verify: `cd server && go test -race ./internal/game/stage/...`
- [ ] Commit: `feat(stage): add stage.json POI/patrol AIWorld, auto-snap, and NPCRoutineComponent`

---

## Phase 2 — Dedicated `systems.NPCRoutine` Engine & Unit Tests

- [ ] Add `server/internal/game/systems/npc_ai.go`:
  - [ ] `NewNPCRoutine(movement *Movement)`, `Name() == "npc_routine"`, `Tick(s, dt)`.
  - [ ] Priority pipeline: home capture → lock pruning/pause/lookAt/grace → moving arrival/stall guard → dwell/idle decision.
  - [ ] All 4 modes: `patrol` (`loop` / `ping_pong`), `poi_roam` (tagged POIs, capacity, `LastPOI` avoidance), `local_shift` (POIs or `RandomWalkableNear`), `anchored`.
  - [ ] Lock API: `AcquireDialogueLock`, `ReleaseDialogueLock`, `RefreshTimedLock`, `ReleaseAllForPlayer`.
- [ ] Add `server/internal/game/systems/npc_ai_test.go` covering all modes, loop/ping_pong, POI capacity/LastPOI, dialogue ref-count locks, merchant timed locks + out-of-range clearing, stall recovery, `RetryAfter` cooldown, and empty-stage sleep.
- [ ] Verify: `cd server && go test -race ./internal/game/systems/...`
- [ ] Commit: `feat(ai): implement dedicated NPCRoutine system with POI slots and interaction pausing`

---

## Phase 3 — Wire `NPCRoutine` & Interaction Locks into `game.go` / `router.go`

- [ ] Wire `npcRoutineSys` in `server/internal/game/game.go` right before `movementSys` in `g.tickSystems`.
- [ ] Call `g.npcRoutineSys.ReleaseAllForPlayer(s, departedID)` in `cleanupCombatForDepartedPlayer`.
- [ ] Hook interaction locks in `server/internal/game/router.go`:
  - [ ] Dialogue start (`AcquireDialogueLock`, or `RefreshTimedLock` for terminal one-shot dialogues).
  - [ ] Dialogue close/interrupt/out-of-range/invalid (`ReleaseDialogueLock` in `closeActiveDialogue`).
  - [ ] Dialogue refresh terminal (`ReleaseDialogueLock` in `refreshActiveDialogue`).
  - [ ] Dialogue choice ended (`ReleaseDialogueLock` in `handleDialogueChoose`).
  - [ ] Merchant `Open` / `Buy` / `Sell` (`RefreshTimedLock(..., 12*time.Second)`).
- [ ] Add `server/internal/game/npc_ai_integration_test.go`.
- [ ] Verify: `cd server && go test -race ./...`
- [ ] Commit: `feat(game): wire NPCRoutine ticks and dialogue/merchant interaction locks`

---

## Phase 4 — Town Archetypes & Populated `coastal_town_square/stage.json`

- [ ] Create `data/archetypes/characters/humanoids/townsfolk.json` (`town_civilian`, `town_traveler`, `town_craftsman`, `market_merchant`, `town_scholar`, calm walking speeds `1.5–2.0 m/s`, no fake dialogue IDs).
- [ ] Update `data/stages/coastal_town_square/stage.json`:
  - [ ] Add ~16 `points_of_interest` across all 4 tiers (`-0.4`, `0.0`, `3.0`, `6.0 m`).
  - [ ] Add 4 `patrol_routes` (`guard_harbor_plaza`, `guard_market_east_gate`, `civilian_plaza_market_loop`, `scholar_terrace_study`).
  - [ ] Preserve all 9 original entities & UUIDs (`...0002`–`...0010`), giving `Town Guard` (`...0004`) and `Town Informant` (`...0010`) movement/routines.
  - [ ] Add 10 new living NPCs (`...0011`–`...0020`).
- [ ] Update `server/internal/game/stage/coastal_stage_contract_test.go`:
  - [ ] Preserve strict checks on all 9 original entities + assert the 10 new NPCs (19 total).
  - [ ] Add `TestCoastalTownSquareAIWorldAndReachability` verifying every POI, every patrol stop, every consecutive route leg, and every NPC spawn is walkable and reachable.
- [ ] Verify: `cd server && go test -race ./...`
- [ ] Commit: `feat(stage): populate coastal_town_square with POIs, patrol routes, and living NPC cast`

---

## Phase 5 — Minimal Client Role Colors & Final Verification

- [ ] Update `client/src/lib/game/entity-visuals.ts` with distinct role colors for Guard, Merchant, Scholar, Craftsman, Traveler, and Civilian (preserving fallback `#d97706` / `#fbbf24`).
- [ ] Update `client/src/lib/game/entity-visuals.spec.ts` with unit tests for all new roles.
- [ ] Verify client tests: `cd client && pnpm test:unit -- entity-visuals.spec.ts`
- [ ] Verify full server suite: `cd server && go test -race ./...`
- [ ] Finalize this roadmap with commit list and verification results.
- [ ] Commit: `feat(client): add role-distinct NPC colors and finalize NPC AI roadmap`
