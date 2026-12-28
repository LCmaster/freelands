# Coastal Town Square — Integration Assessment, Client Guide & Server Specification

Integration milestone for the Blender-authored Coastal Town Square package ([`coastal-town-square-gameplay/`](../../coastal-town-square-gameplay/README.md)) into Freelands.

> **Milestone status:** **Client-side integration complete (pending live end-to-end playability until server-side changes S1–S5 land).**  
> Per the repository collaboration boundary, **no production Go server files were modified**, no existing `data/stages/*.json` files were modified, and the source package (`coastal-town-square-gameplay/` and `data/stages/coastal_town_square.blend`) remains untouched.

---

## 1. Repository Integration Assessment

### Current Code Path Map

| Area | Existing Location(s) | Current Behavior |
|---|---|---|
| Stage definitions & loading | `server/internal/game/stage/loader.go`, `data/stages/*.json` | Loads `*.json` (`version: 1`) with `width`/`height > 0`, `spawn_points`, `spawn_sources`, `entities`. Ignores `.blend`/`.glb`. |
| Stage bounds & coordinates | `server/internal/game/stage/stage.go`, `server/internal/game/stage/transform.go`, `client/src/lib/game/approach.ts` | Right-handed Y-up meters. Server enforces `[0, Width] × [0, Height]` via `ClampPosition` / `IsInBounds`. Client previously hardcoded `STAGE_SIZE = 40` and clamped `[0, stageSize]`. |
| Visual asset resolution & rendering | `client/src/lib/game/StageScene.svelte`, `StageEntity.svelte`, `entity-visuals.ts`, `meshes/*.svelte` | Procedural flat green plane + `GridHelper` and procedural Three.js box/cylinder meshes. Previously had no GLB loader or stage registry. |
| Entity spawning & archetypes | `server/internal/game/stage/loader.go`, `data/archetypes/**/*.json` | Canonical IDs prefixed by relative path (`/structures/buildings/inn/inn_building`, `/structures/doors/wooden/inn_door`, etc.). Parent-child `WorldTransform` supported via `parent_id`. |
| Movement & position updates | `server/internal/game/systems/movement.go`, `server/internal/game/router.go`, `server/internal/protocol/payloads.go` | `player.move` sends `{ x, z }` only. Straight-line waypoint move clamped to `[0, Width] × [0, Height]`; keeps `tr.Position.Y` unchanged. |
| Collision & obstacle handling | *(none)* | Explicitly noted in `systems/movement.go:40-41`: *"walkability and obstacle reachability are separate concerns not yet modeled here."* |
| Traversal & multi-elevation | *(none)* | No walkable surface mesh, no elevation sampling, no stair/ramp/seam graph. |
| Interaction, targeting & combat | `server/internal/game/stage/stage.go` (`ResolveInteractable`), `systems/attack.go`, `systems/door.go`, `systems/dialogue.go`, `systems/loot.go` | Range checks are 2D XZ-only (`dx*dx + dz*dz`). `loot.go:252` resets `dropPos.Y = 0`. `ai.go:370` wanders at `Y = 0`. |
| Stage transitions & spawn points | `server/internal/game/transitions.go`, `server/internal/game/router.go` (`handleStageLoaded`) | `stage.load` sends `{ stage_id, stage_name }`. Client replies `stage.loaded` `{ stage_id }`. Server spawns at `ResolveSpawnPoint(spawn)` clamped to bounds. |
| Client/server synchronization | `server/internal/network/game_adapter.go`, `server/internal/game/snapshot.go`, `client/src/lib/protocol/` | 20 Hz tick snapshots send full `EntitySnapshot` with `position { x, y, z }` and `rotation { x, y, z, w }`. Y-elevation is already replicated on the wire. |

### Five-Part Integration Assessment

1. **Already reusable:**
   - Right-handed Y-up meter coordinate system in Go (`stage/transform.go`), WebSocket protocol, and Three.js client.
   - Full 3D `position { x, y, z }` and `rotation { x, y, z, w }` replication in `snapshot` and `player.respawned`.
   - Parent-child entity transforms (`WorldTransform`) matching the `MKR_Entity_*` → `MKR_Door_*` hierarchy.
   - Archetype catalog (`data/archetypes/`): all **9** mapped archetype IDs in `gameplay-markers.json` already exist and validate against the catalog (verified by `TestCoastalTownSquareMarkersAgainstArchetypeCatalog`).
   - Client interaction UI, click colliders, hover rings, approach controller, camera orbit/follow (`delta` shift preserving angle), dialogue/quest/shop/combat/inventory systems.
2. **Missing:**
   - Authoritative server-side static collision loader and movement/spawn blocker (`collision.glb`).
   - Authoritative server-side traversal mesh loader, elevation sampling, and explicit seam adjacency graph (`traversal.glb`).
   - Explicit min/max world bounds (`min_x`, `max_x`, `min_z`, `max_z`) on `Stage` and `StageFile`.
   - Elevation-aware vertical distance checks for interaction/combat/contemplation zones and Y-preserving loot drops / AI wandering.
   - Stage JSON definition for Coastal Town Square (`data/stages/coastal_town_square.json`).
   - Previously missing on client: GLB stage visual loader, stage presentation registry, negative/asymmetric bounds support, and procedural shell suppression for authored buildings/doors.
3. **Needs to change:**
   - Client bounds, camera framing, shadow frustum, and move-marker height (`y + 0.06` instead of `0.05`) — **completed in this milestone**.
   - Client `stage.load` handshake to preload visual GLB before sending `stage.loaded` — **completed in this milestone**.
   - Server `Stage.ClampPosition`, `IsInBounds`, `loader.go`, `systems/movement.go`, `systems/loot.go`, `systems/ai.go`, `systems/attack.go`, `ResolveInteractable`, `IsAtPlaceOfContemplation`, and `LoadStagePayload` — **specified in Section 5 for user implementation**.
4. **Can be implemented without server changes (done here):**
   - Repeatable runtime visual asset placement (`client/static/stages/coastal_town_square/visual.glb`).
   - Optional forward-compatible `LoadStagePayload` fields (`stage_slug?`, `bounds?`, `visual_asset?`).
   - Stage presentation registry (`stage-registry.ts`), cached GLB loader (`stage-visual-loader.ts`), `AuthoredStageEnvironment.svelte`.
   - Explicit `StageBounds` support across `approach.ts`, `StageScene.svelte`, `StageCanvas.svelte`, and `world-state.svelte.ts`.
   - Selective procedural shell suppression (`shouldHideProceduralShell`) keeping click colliders, nameplates, NPCs, players, creatures, items, and loot bags intact.
   - Unit tests, real Chromium WebGL rendering test, and read-only Go contract tests.
5. **Requires server-side implementation (blocked pending user work):**
   - All five items **S1–S5** detailed in Section 5 below.

---

## 2. Source Stage Package Audit & Runtime Asset Pipeline

Inspected directly from `coastal-town-square-gameplay/`:

| Artifact | Size | Contents & Verified Structure | Consumer |
|---|---:|---|---|
| `coastal_town_square_gameplay.blend` | 2.8 MB | Source-of-truth editable Blender working copy (`Stage/{Visual, Collision, Traversal, Gameplay Markers, Reference}`). | Authoring only |
| `exports/visual.glb` | 6,053,412 B | `683` nodes, `39` unique meshes (instanced), `34` materials (`17` with packed PNG `baseColorTexture`), `197` primitives with `COLOR_*` vertex colors, `683/683` nodes with `extras` (`source_asset`, `freelands_source_name`, `freelands_role`). Y-up AABB: `[-400, -2.4, -400]` to `[400, 20.559, 400]` (driven by oversized water plane). | Client only (`client/static/stages/coastal_town_square/visual.glb`) |
| `exports/collision.glb` | 649,796 B | `390` nodes, `390` unit-scale meshes, `0` textures, `390/390` nodes with `extras` (`freelands_role`, `freelands_collision_kind`, `freelands_shape`: **`box`: 201, `cylinder`: 189**, `freelands_source_name`). Y-up AABB: `[-49.894, -1.637, -84.132]` to `[94.531, 13.116, 48.317]`. | Server only (never shipped to `client/static/`) |
| `exports/traversal.glb` | 199,912 B | `8` single-component meshes (`0` degenerate tris, `0` duplicate faces, all upward normals), `8/8` nodes with `extras` (`freelands_role`, `freelands_surface_type`, `freelands_walkable`). Y-up AABB: **`[-51.3, -0.58, -75.6]` to `[86.4, 9.824, 47.86]`**. | Server only (never shipped to `client/static/`) |
| `gameplay-markers.json` | 19 KB | `16` markers (`5` spawn points, `3` buildings, `3` parented doors, `1` forest portal, `2` NPC spawns, `2` unmapped landmarks), `traversal_validation`, and `8` exact 1 mm shared-vertex seam pairs. | Stage JSON generation & contract tests |
| `authoring-notes.md`, `README.md`, `screenshots/*.png` | 8 PNGs | Authoring record and visual verification renders. | Documentation |

### Repeatable Client Asset Sync

- `coastal-town-square-gameplay/exports/visual.glb` is copied verbatim to `client/static/stages/coastal_town_square/visual.glb` and served at `/stages/coastal_town_square/visual.glb`.
- Verified identical SHA-256: `d28346bd932321d04244f22d531f7a7b3599863cc238456543aed63405bc655d`.
- `collision.glb` and `traversal.glb` are **intentionally excluded** from `client/static/` so the client cannot become authoritative for gameplay geometry.

---

## 3. Stage Bounds & Coordinate System

- **Coordinate conversion:** Blender Z-up (`METRIC`, `scale_length = 1.0`) → Freelands / Three.js / glTF Y-up:
  - `freelands_pos = (blender.x, blender.z, -blender.y)`
  - `freelands_quat_xyzw = (bx, bz, -by, bw)`
- **Why `visual.glb` bounds must NOT be used:** `VIS_Coastal_Water_Plane` spans `X ∈ [-400, 400]`, `Z ∈ [-400, 400]` (640,000 m²), which would break camera framing, shadow resolution, and playable boundary clamping.
- **Authoritative playable bounds (from `traversal.glb` Y-up AABB):**
  - `minX = -51.3`, `maxX = 86.4` (width `137.7 m`)
  - `minZ = -75.6`, `maxZ = 47.86` (depth `123.46 m`)
  - `minY = -0.58`, `maxY = 9.824` (tiers at `0.0 m`, `3.0 m`, `6.0 m`)
  - Note: No shifting or re-centering is applied. World coordinates match `gameplay-markers.json` and the glTF Y-up export directly.
- **Every current server call site assuming `[0, Width] × [0, Height]` or `Y = 0`:**
  - `server/internal/game/stage/stage.go:155-172` (`ClampPosition`, `IsInBounds`)
  - `server/internal/game/stage/stage.go:384, 509, 685, 691, 695` (spawn/respawn/radius sampling)
  - `server/internal/game/stage/loader.go:377-381` (`sf.Width <= 0 || sf.Height <= 0`)
  - `server/internal/game/systems/movement.go:42, 69, 82` (`ClampPosition`, preserves old `Y`)
  - `server/internal/game/systems/attack.go:171` (`ClampPosition` during chase)
  - `server/internal/game/systems/ai.go:118, 123, 330, 371-373` (`ClampPosition`, `randomDestination` hardcodes `Y: 0`)
  - `server/internal/game/systems/loot.go:165-169, 252-253` (`[0.5, Width-0.5]`, `dropPos.Y = 0`)

---

## 4. Client-Side Integration Summary

### Added / Modified Client Files

- **Added:**
  - `client/static/stages/coastal_town_square/visual.glb` — verbatim runtime copy of `exports/visual.glb`
  - `client/src/lib/game/stage-registry.ts` — explicit `StageBounds`, `StageCameraConfig`, `StagePresentationConfig`, Coastal Town Square config, legacy stage registry, and `resolveStagePresentation`
  - `client/src/lib/game/stage-visual-loader.ts` — cached `GLTFLoader` wrapper preserving transforms, packed textures, vertex colors, and `userData` extras, plus `isWalkableVisualClickHit` (filters `VIS_Coastal_Water_Plane` and vertical walls `normal.y < 0.45`)
  - `client/src/lib/game/AuthoredStageEnvironment.svelte` — renders cached GLB scene and routes walkable surface clicks
  - `client/src/lib/game/stage-registry.spec.ts` — unit tests for bounds/registry/override/legacy fallback
  - `client/src/lib/game/authored-stage.svelte.spec.ts` — real Chromium WebGL test loading `visual.glb` and mounting `<StageCanvas>`
- **Modified:**
  - `client/src/lib/protocol/{types,guards,parse}.ts` — strictly optional `stage_slug`, `bounds`, `visual_asset` on `stage.load`
  - `client/src/lib/game/approach.ts` — generalized from `stageSize: number` to `StageBounds | number` (supports negative/asymmetric bounds)
  - `client/src/lib/game/entity-visuals.ts` — recognizes `/structures/doors/wooden/inn_door` and exports `shouldHideProceduralShell`
  - `client/src/lib/game/StageEntity.svelte` — hides only procedural building/door `<BuildingMesh>` shells when `hideAuthoredShells` is `true`, keeping click colliders, highlight rings, nameplates, actors, creatures, items, and loot bags intact
  - `client/src/lib/game/StageScene.svelte` & `StageCanvas.svelte` — renders `<AuthoredStageEnvironment>` when configured, preserves green plane + grid for legacy stages, frames orthographic camera & 2048px shadow map from stage config, resets camera focus on stage change, places move marker at click surface `y + 0.06`
  - `client/src/lib/game/world-state.svelte.ts` — tracks `stageId`/`stageConfig`, preloads visual GLB on `stage.load` before sending `stage.loaded` (with stale-load cancellation sequence counter)
  - `client/src/routes/play/+page.svelte` — passes `stageId` and `stageConfig` to `<StageCanvas>`
  - `client/src/lib/game/{approach,entity-visuals}.spec.ts` & `client/src/lib/protocol/protocol.spec.ts` — extended unit tests
- **Server test-only addition (zero production Go edits):**
  - `server/internal/game/stage/coastal_stage_contract_test.go` — validates all 16 authored markers against the Go archetype catalog, pins the current `[0, Width] × [0, Height]` negative-coordinate clamping gap, and includes `t.Skip` acceptance stubs for S1–S5.

---

## 5. Server-Side Implementation Specification (S1–S5)

### S1 — Explicit Min/Max Stage Bounds
- **Existing code location:** `server/internal/game/stage/stage.go` (`Stage`, `New`, `ClampPosition`, `IsInBounds`, `AddPlayer`, `RespawnPlayer`, `RandomPointInRadius`), `server/internal/game/stage/loader.go` (`StageFile`, `loadStageFile`), `server/internal/game/systems/loot.go:165-169`, `server/internal/game/systems/ai.go:369-375`.
- **Current behavior:** `Stage` stores only `Width` and `Height` (`float32`), enforcing `[0, Width] × [0, Height]`. Negative Coastal Town Square coordinates like `MKR_Spawn_InnEntrance` (`-14.6, 3.0, -7.6`) and `MKR_Spawn_ContemplationHallEntrance` (`8.8, 6.0, -24.5`) fail `IsInBounds` and clamp to `0` (verified by `TestCurrentStageBoundsClampExposesNegativeCoordinateGap`).
- **Required behavior:** Support explicit world-space `Bounds { MinX, MaxX, MinZ, MaxZ float64 }`. Legacy JSON files supplying only `width`/`height` continue to derive `{ 0, width, 0, height }`. Clamp and bounds-check positions, loot bag offsets (`+0.5` inset from `MinX/MinZ`, `-0.5` from `MaxX/MaxZ`), and `randomDestination` against `Bounds`.
- **Suggested minimal data contract:**
  ```json
  "bounds": { "min_x": -51.3, "max_x": 86.4, "min_z": -75.6, "max_z": 47.86 }
  ```
- **Relevant test cases:** `TestCoastalStage_S1_ExplicitMinMaxBounds` (accepts negative spawns unchanged, clamps out-of-bounds to `[-51.3, 86.4] × [-75.6, 47.86]`, preserves legacy `width`/`height` stages).
- **Dependencies:** None (prerequisite for S2–S5).

### S2 — Authoritative Static Collision Ingestion & Blocking
- **Existing code location:** `server/internal/game/stage/loader.go`, `server/internal/game/stage/stage.go`, `server/internal/game/systems/movement.go`.
- **Current behavior:** No static environment collision exists; entities walk straight through buildings, retaining walls, rocks, trees, and into the sea.
- **Required behavior:** Load optional `collision.glb` referenced by stage JSON using glTF node extras — do **not** infer primitive type from mesh silhouette alone and do **not** introduce a full physics engine:
  - `freelands_shape == "box"` → oriented bounding box (OBB) from node's local POSITION accessor `[min, max]` and world unit-scale TRS transform (`201` objects).
  - `freelands_shape == "cylinder"` → vertical cylinder (`center`, `radius = (maxX - minX) * 0.5`, `minY`, `maxY`) (`189` objects).
  - Retain `freelands_collision_kind` (`solid_building`, `boundary_wall`, `retaining_wall`, `water_boundary`, `solid_tree_trunk`, etc.) for filtering/debug queries.
  - Reject or slide movement sweeps against static blockers using a configurable actor cylinder radius (e.g. `0.35 m`), checking vertical overlap so lower-tier blockers do not block elevated walkways.
  - Note: Keep `Harbor_Gatehouse` and `East_Forest_Gate` archways open (already split L/R into 4 `solid_gate_tower` boxes).
- **Suggested minimal data contract:**
  ```json
  "collision_asset": "stages/coastal_town_square/collision.glb"
  ```
- **Relevant test cases:** `TestCoastalStage_S2_CollisionBlocksWallsAndWater` (blocks movement through Inn wall, retaining walls, Harbor quay water boundary; allows passing through Harbor Gate archway, East Forest Gate archway, Inn porch, Stables, Blacksmith).
- **Dependencies:** S1.

### S3 — Authoritative Multi-Elevation Traversal Surfaces & Explicit Seam Connectivity
- **Existing code location:** `server/internal/game/stage/loader.go`, `server/internal/game/stage/stage.go`, `server/internal/game/systems/movement.go`.
- **Current behavior:** Movement preserves the entity's starting `tr.Position.Y` and moves in a straight line regardless of terrain height, stairs, ramps, or disconnected ledges.
- **Required behavior:** Load optional `traversal.glb` (`8` meshes, `TRV_*`, `freelands_walkable == true`) and explicit seam pairs (from stage JSON or `gameplay-markers.json` `traversal_shared_vertex_pairs` — **never** infer adjacency from proximity alone):
  - Track the actor's active traversal surface ID alongside `(x, y, z)` (resolving initial surface on spawn via `(x, y, z)` vertical containment).
  - Sample exact surface triangle `y` height as the actor moves across flat tiers (`0 m`, `3 m`, `6 m`), sloped stair quads (`TRV_Central_Stairs`, `TRV_Grand_Stairs`), and curved ramp (`TRV_West_Wagon_Ramp`).
  - Permit surface transitions **only** across the `8` explicit shared-vertex seam edges (`0.000 m` gap at `1 mm` quantization):
    1. `TRV_Tier1_Ground` ↔ `TRV_Central_Stairs`
    2. `TRV_Central_Stairs` ↔ `TRV_Tier2_Plaza`
    3. `TRV_Tier1_Ground` ↔ `TRV_West_Wagon_Ramp`
    4. `TRV_West_Wagon_Ramp` ↔ `TRV_Tier2_Plaza`
    5. `TRV_Tier2_Plaza` ↔ `TRV_NW_Terrace_Ledge`
    6. `TRV_Tier2_Plaza` ↔ `TRV_Grand_Stairs`
    7. `TRV_Grand_Stairs` ↔ `TRV_Tier3_HighTerrace`
    8. `TRV_Tier1_Ground` ↔ `TRV_Harbor_Quay_And_Pier`
  - Reject direct jumps between disconnected surfaces (e.g., `TRV_NW_Terrace_Ledge` at `+3 m` ↔ `TRV_Tier3_HighTerrace` at `+6 m`, or walking sideways off `TRV_West_Wagon_Ramp` onto `TRV_Tier1_Ground`).
  - When a `player.move` request targets a surface not connected to the current edge or blocked by a gap, either stop cleanly at the boundary or reject with `ErrCannotMove`.
- **Suggested minimal data contract:**
  ```json
  "traversal_asset": "stages/coastal_town_square/traversal.glb",
  "traversal_seams": [
    { "source": "TRV_Central_Stairs", "destination": "TRV_Tier1_Ground" }
  ]
  ```
- **Relevant test cases:** `TestCoastalStage_S3_TraversalMultiElevationAndSeams` (walks T1→Central Stairs→T2→Grand Stairs→T3 updating `Y` `0→3→6`; walks T1→West Wagon Ramp→T2; walks T1→Harbor Quay/Pier `0→-0.4`; rejects direct `NW_Terrace_Ledge`→`Tier3` step and side-drop off ramp).
- **Dependencies:** S1, S2.

### S4 — Elevation-Aware Spatial Queries, Interaction, Combat & Loot Drop
- **Existing code location:** `server/internal/game/stage/stage.go` (`ResolveInteractable`, `IsAtPlaceOfContemplation`), `server/internal/game/systems/attack.go:147-149, 369-372`, `server/internal/game/systems/loot.go:252-253`, `server/internal/game/systems/ai.go:369-375`.
- **Current behavior:** All interaction/combat/contemplation range checks ignore `Y` delta (`dx*dx + dz*dz`). `loot.go:253` hardcodes `dropPos.Y = 0` (dropping Tier 2/3 items underneath the plaza floor). `ai.go:372` hardcodes `Y: 0` on random wander.
- **Required behavior:**
  - Add a vertical delta guard (`|Δy| <= maxInteractElevation`, e.g., `2.0 m` or 3D distance check) so players on Tier 1 cannot talk to NPCs or open doors on Tier 2 directly above them, and Tier 2 cannot interact straight through the retaining wall to Tier 3.
  - Keep `dropPos.Y = tr.Position.Y` (projected onto the active traversal surface if S3 is active) instead of resetting to `0`.
  - Keep AI wander destinations projected onto the creature's reachable traversal surface and elevation.
- **Suggested minimal data contract:** No wire change required.
- **Relevant test cases:** `TestCoastalStage_S4_ElevationAwareInteractionAndLoot` (blocks Tier 1→Tier 2 cross-tier talk/door/attack; loot dropped on Tier 2 remains at `Y = 3.0`, on Tier 3 at `Y = 6.0`).
- **Dependencies:** S1, S3.

### S5 — Stage JSON, Marker-Driven Entities & `stage.load` Metadata
- **Existing code location:** `data/stages/coastal_town_square.json` *(new, once S1–S4 land)*, `server/internal/protocol/payloads.go` (`LoadStagePayload`), `server/internal/game/events/events.go` (`StageLoadAssigned`), `server/internal/network/game_adapter.go:86-91`.
- **Current behavior:** `LoadStagePayload` emits only `{ stage_id, stage_name }`. Portals in `inn.json`, `outfitter.json`, `contemplation_hall.json`, and `town_skirt_forest.json` point to legacy `town_square` (`11111111-1111-4111-8111-111111111111`).
- **Required behavior:**
  - Create `coastal_town_square.json` (using distinct UUID `11111111-1111-4111-8111-111111111112` during side-by-side rollout, leaving legacy `town_square.json` untouched for regression testing).
  - Extend `LoadStagePayload` with optional `stage_slug`, `bounds`, and `visual_asset` (client parser **already accepts** these fields).
  - Consider adding optional `y?: float64` hint on `MoveRequestPayload` only if future stages add vertically stacked overlapping walkable floors (current Coastal Town Square has zero exact overlapping deck conflicts on Tier 2/3, so `{ x, z }` suffices for this milestone with active-surface tracking).
- **Suggested minimal data contract:**
  ```json
  {
    "stage_id": "11111111-1111-4111-8111-111111111112",
    "stage_name": "Coastal Town Square",
    "stage_slug": "coastal_town_square",
    "bounds": { "min_x": -51.3, "max_x": 86.4, "min_z": -75.6, "max_z": 47.86 },
    "visual_asset": "/stages/coastal_town_square/visual.glb"
  }
  ```
- **Relevant test cases:** `TestCoastalStage_S5_StageLoadMetadata` (verifies `stage.load` emits optional metadata without breaking legacy `town_square` clients).
- **Dependencies:** S1–S4.

---

## 6. Unresolved Asset, Archetype & Marker References

### Complete 16-Marker Validation (Y-up Space vs. `traversal.glb` & `collision.glb`)

Every marker was validated geometrically against the exported GLB triangles and OBB/cylinder colliders (with `0.35 m` actor radius padding on spawns and NPCs):

| Marker | Kind | Freelands Y-up `(x, y, z)` | Traversal Hit (`|Δy|`) | Collision Overlap | Archetype Status |
|---|---|---|---|---|---|
| `MKR_Spawn_Default` | `spawn_point` | `(0.00, 3.00, -0.50)` | `TRV_Tier2_Plaza` (`0.000 m`) | None (clear) | Spawn ID: `default` |
| `MKR_Spawn_NorthGate` | `spawn_point` | `(40.50, 0.00, 4.10)` | `TRV_Tier1_Ground` (`0.000 m`) | None (clear) | Spawn ID: `north_gate` |
| `MKR_Spawn_InnEntrance` | `spawn_point` | `(-14.60, 3.00, -7.60)` | `TRV_Tier2_Plaza` (`0.000 m`) | None (clear) | Spawn ID: `inn_entrance` |
| `MKR_Spawn_OutfitterEntrance` | `spawn_point` | `(15.00, 3.00, -5.20)` | `TRV_Tier2_Plaza` (`0.000 m`) | None (clear) | Spawn ID: `outfitter_entrance` |
| `MKR_Spawn_ContemplationHallEntrance` | `spawn_point` | `(8.80, 6.00, -24.50)` | `TRV_Tier3_HighTerrace` (`0.000 m`) | None (clear) | Spawn ID: `contemplation_hall_entrance` |
| `MKR_NPC_TownGuard` | `npc_spawn` | `(-4.80, 0.00, 19.00)` | `TRV_Tier1_Ground` (`0.000 m`) | None (clear) | Valid (`/characters/humanoids/guards/town_guard`) |
| `MKR_NPC_TownInformant` | `npc_spawn` | `(3.80, 3.00, -3.20)` | `TRV_Tier2_Plaza` (`0.000 m`) | None (clear) | Valid (`/characters/humanoids/informant/town_informant`) |
| `MKR_Entity_Inn` | `entity_building` | `(-19.17, 3.00, -13.23)` | `TRV_Tier2_Plaza` (`0.000 m`) | Inside `COL_Building_TheInn_Main` *(expected)* | Valid (`/structures/buildings/inn/inn_building`) |
| `MKR_Door_Inn` | `entity_door` | `(-16.37, 3.00, -10.88)` | `TRV_Tier2_Plaza` (`0.000 m`) | None (clear) | Valid (`/structures/doors/wooden/inn_door`) |
| `MKR_Entity_Outfitter` | `entity_building` | `(14.58, 3.00, -11.07)` | `TRV_Tier2_Plaza` (`0.000 m`) | Inside `COL_Building_TheOutfitter_Main` *(expected)* | Valid (`/structures/buildings/outfitter/outfitter_building`) |
| `MKR_Door_Outfitter` | `entity_door` | `(15.62, 3.00, -7.65)` | `TRV_Tier2_Plaza` (`0.000 m`) | None (clear) | Valid (`/structures/doors/wooden/inn_door`) |
| `MKR_Entity_HallOfContemplation` | `entity_building` | `(8.80, 6.00, -34.50)` | `TRV_Tier3_HighTerrace` (`0.000 m`) | Inside `COL_Building_HallOfContemplation_Nave` *(expected)* | Valid (`/structures/buildings/contemplation_hall/contemplation_hall_building`) |
| `MKR_Door_HallOfContemplation` | `entity_door` | `(8.80, 6.00, -27.73)` | `TRV_Tier3_HighTerrace` (`0.000 m`) | None (clear) | Valid (`/structures/doors/wooden/inn_door`) |
| `MKR_Portal_ForestEntrance` | `entity_portal` | `(44.15, 0.00, 3.38)` | `TRV_Tier1_Ground` (`0.000 m`) | None (clear) | Valid archetype, **logical replacement** (`north_gate` / East Forest Gate) |
| `MKR_Landmark_PlazaWell` | `unmapped_landmark` | `(0.00, 3.00, -5.40)` | `TRV_Tier2_Plaza` (`0.000 m`) | Inside `COL_Prop_PlazaWell` *(expected)* | **Unresolved** (`well` vs `/props/town/fountain`) |
| `MKR_Landmark_HarborGate` | `unmapped_landmark` | `(-8.10, 0.00, 24.30)` | `TRV_Tier1_Ground` (`0.000 m`) | None (clear) | **Unresolved** (no destination harbor stage) |

### Open Design / Reference Decisions

1. **Central Well vs. `Town Fountain`:** `MKR_Landmark_PlazaWell` intentionally omits an entity/archetype ID until decided whether to reuse `/props/town/fountain` or add a well archetype.
2. **Forest Entrance / `north_gate` naming:** `MKR_Portal_ForestEntrance` reuses entity ID `...0005` on the East Forest Gate; decide whether `north_gate` spawn ID should stay for portal compatibility or be renamed when migrating portals.
3. **Harbor Gate destination:** No destination port/sea stage exists yet.
4. **Decorative buildings without archetypes:** `VIS_Inst_Apothecary`, `VIS_Inst_Blacksmith`, and `VIS_Inst_Stables` have no corresponding archetype IDs or interior stages.
5. **Baked static doors:** Doors inside the authored building meshes do not animate `DoorComponent.is_open` swings; client keeps invisible click colliders/rings active via `shouldHideProceduralShell`.
6. **No bridge-over-path fixture:** This coastal hillside town tests multi-tier terraces, stairs, and a curved wagon ramp, not an overpass bridge.

---

## 7. Playability & Regression Test Report

### Verified Working (Executed)

- **Asset integrity:** `visual.glb` copied verbatim (`SHA-256: d28346bd932321d04244f22d531f7a7b3599863cc238456543aed63405bc655d`, `6,053,412` bytes). Source `data/stages/coastal_town_square.blend` untouched (`SHA-256: c6aef192d13ba3b9819a0d31d2e6e6a9d52f9eba3a934d1feba66749a0b5c36f`). `collision.glb` and `traversal.glb` are excluded from `client/static/`.
- **Client typecheck (`pnpm check`):** `svelte-check found 0 errors and 0 warnings`.
- **Client Node unit tests (`pnpm exec vitest run --project server`):** `14 passed (14)` test files, `92 passed (92)` tests (including `stage-registry.spec.ts`, negative/asymmetric bounds in `approach.spec.ts`, authored shell suppression in `entity-visuals.spec.ts`, and `stage.load` extensions in `protocol.spec.ts`).
- **Client Chromium WebGL browser test (`authored-stage.svelte.spec.ts`):** `1 passed (1)` test file, `2 passed (2)` tests (`1.54s` via installed Chromium `chromium-1254` with ANGLE/SwiftShader):
  - Loads real `/stages/coastal_town_square/visual.glb` preserving `683` top-level nodes, `>= 683` primitive meshes, `>= 39` geometries, `17` packed textures, `>= 197` vertex-color primitives, `683/683` nodes with `userData` extras, exact Y-up landmark positions (`VIS_Inst_Hall_of_Contemplation`, `VIS_Inst_The_Inn`, `VIS_Inst_The_Outfitter`), caching, and `isWalkableVisualClickHit` filtering (`VIS_Coastal_Water_Plane` and vertical normals rejected).
  - Mounts `<StageCanvas>` with `COASTAL_TOWN_SQUARE_CONFIG` and marker-derived entities, producing a non-zero `<canvas>` with zero runtime errors.
  - Note: Playwright `1.64.1` expects `chromium_headless_shell-1248`, while the local machine has `chromium-1254`; test ran using an ephemeral Vitest config pointing at `/home/luizv/.cache/ms-playwright/chromium-1254/chrome-linux64/chrome` (deleted automatically after the run).
- **Client lint (`pnpm lint`):** `prettier --check . && eslint .` passed cleanly (`All matched files use Prettier code style!`).
- **Client production build (`pnpm build`):** succeeded (`✓ built in 2.94s`).
- **Server Go tests (`cd server && go test ./...`):** all packages passed (including `TestCoastalTownSquareMarkersAgainstArchetypeCatalog` and `TestCurrentStageBoundsClampExposesNegativeCoordinateGap`, with `TestCoastalStage_S1..S5` explicitly skipped).

### Blocked on Server-Side Implementation (Cannot Be Claimed Playable Yet)

| Playability Test | Status | Blocking Change |
|---|---|---|
| Live server spawns player into Coastal Town Square at `(0, 3, -0.5)` / negative spawns | **Blocked** | S1, S5 |
| Player walks freely around square and enters/leaves accessible areas | **Blocked** | S1, S3 |
| Player cannot walk through buildings, walls, rocks, tree trunks, or water | **Blocked** | S2 |
| Player traverses Central Stairs (`0→3 m`), Grand Stairs (`3→6 m`), West Wagon Ramp (`0→3 m`), Harbor Quay/Pier (`0→-0.4 m`) with authoritative elevation | **Blocked** | S3 |
| Player cannot jump across disconnected surfaces (`NW_Terrace_Ledge` ↔ `Tier3`, ramp sides) | **Blocked** | S3 |
| Cross-tier interaction/combat isolation & Tier 2/3 loot drop elevation | **Blocked** | S4 |
| Live portal round-trips (`Inn`, `Outfitter`, `Hall of Contemplation`, `Town Skirt Forest`) | **Blocked** | S5 |
