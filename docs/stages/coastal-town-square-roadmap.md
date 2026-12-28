# Coastal Town Square — Fine-Grained Implementation Roadmap

Actionable, checkable implementation roadmap for making the Blender-authored **Coastal Town Square** playable end-to-end against the authoritative Go server and SvelteKit/Three.js client.

> **Status:** Planning roadmap only — **zero code, asset, or config edits have been made yet.**  
> **Companion docs:** [coastal-town-square-integration.md](./coastal-town-square-integration.md) · [NETWORK_PROTOCOL.md](../NETWORK_PROTOCOL.md) · [gameplay-markers.json](../../coastal-town-square-gameplay/gameplay-markers.json)

---

## Agreed Architecture & Decisions

| Concern | Decision |
|---|---|
| Stage directory layout | Folder-based package at `data/stages/coastal_town_square/` containing `stage.json`, `visual.glb`, `collision.glb`, and `traversal.glb`. Deprecated flat `data/stages/*.json` files remain untouched for now so existing server tests stay green. |
| Default stage | Switch `GAME_DEFAULT_STAGE` / `--default-stage` default to `coastal_town_square` (`config.go`, `config_test.go`, `.env`, `.env.example`). |
| Unresolved markers | Omit `MKR_Landmark_PlazaWell` (unresolved vs. `/props/town/fountain`) and `MKR_Landmark_HarborGate` (no destination stage yet) from `stage.json`. Keep East Forest Gate as `MKR_Portal_ForestEntrance` (`11111111-0000-4000-8000-000000000005`). |
| Visual asset delivery | Single source of truth in `data/stages/coastal_town_square/visual.glb`, served by Go HTTP at `GET /api/stages/{slug}/visual.glb` (`Content-Type: model/gltf-binary`). Remove duplicate `client/static/stages/coastal_town_square/visual.glb`. Never serve `collision.glb`, `traversal.glb`, or `stage.json`. |
| Server glTF parsing | Add `github.com/qmuntal/gltf` (`gltf.Open`, `modeler.ReadPosition`, `modeler.ReadIndices`, `node.Extras`) to `server/go.mod`. |
| Stage bounds (S1) | Explicit `StageBounds { MinX, MaxX, MinZ, MaxZ float64 }` (`[-51.3, 86.4] × [-75.6, 47.86]`, exact `traversal.glb` Y-up AABB — never `visual.glb`'s `[-400, 400]` ocean plane). |
| Static collision (S2) | `CollisionWorld` built from `collision.glb` (`201` rotated OBBs + `189` vertical cylinders via `extras["freelands_shape"]` and `extras["freelands_collision_kind"]`), `+0.15 m` vertical foot clearance, XZ AABB broadphase. |
| Traversal & seams (S3a) | `TraversalWorld` built from `traversal.glb` (`8` single-component surfaces with `4.0 m` uniform 2D XZ spatial grid). Seams auto-derived strictly from exact `1 mm` shared boundary edges (never proximity-inferred), with optional `traversal_seams` allowlist override in `stage.json`. |
| Pathfinding (S3b) | Runtime-built per-surface `0.5 m` multi-layer `NavGrid` carved by `collision.glb` (`+0.35 m` actor radius, `1.8 m` height), linked strictly across the `8` shared-vertex seams. Binary-heap A* + line-of-sight string-pulling keeping seam crossings explicit. |
| `player.move` semantics | Optional `y?: float64` elevation hint in `MoveRequestPayload`. Blocked/off-navmesh clicks snap to the nearest walkable cell within `3.0 m` (preferring elevation near `y`); returns `ErrCannotMove` if no snap or path exists. |
| Elevation awareness (S4) | `|Δy| <= 2.0 m` guard on `ResolveInteractable`, `IsAtPlaceOfContemplation`, `Attack.Attack`, `Attack.Tick`, and client `StageScene.svelte` highlight rings. Remove `dropPos.Y = 0` in `loot.go` (`|Δy| <= 1.5 m` for bag gathering); preserve `Y` in `ai.go` wander. |
| Server ownership | Full Go server implementation (S1–S5) approved for execution once this roadmap is kicked off. |

### Phase Dependency Graph

```mermaid
flowchart TD
    P0["Phase 0: Stage Folder, qmuntal/gltf & Default Config"]
    P1["Phase 1: Folder Discovery & Explicit Bounds (S1)"]
    P2["Phase 2: glTF Static Collision World (S2)"]
    P3["Phase 3: glTF Traversal Surfaces & Exact Seams (S3a)"]
    P4["Phase 4: Multi-Layer NavGrid, A* & Movement (S3b)"]
    P5["Phase 5: Elevation-Aware Gameplay Systems (S4)"]
    P6["Phase 6: Wire Protocol & HTTP Visual Asset Endpoint (S5)"]
    P7["Phase 7: Client Protocol, Asset URL & Elevation Polish"]
    P8["Phase 8: Contract Tests, CI Gates & Live Playtest"]

    P0 --> P1
    P1 --> P2
    P1 --> P3
    P2 --> P4
    P3 --> P4
    P4 --> P5
    P1 --> P6
    P4 --> P6
    P6 --> P7
    P5 --> P8
    P7 --> P8
```

---

## Phase 0 — Stage Folder Package, Dependencies & Default Stage Config

**Goal:** Establish `data/stages/coastal_town_square/` as the single source of truth, add `github.com/qmuntal/gltf`, remove the duplicate client static GLB, and flip the default stage config to `coastal_town_square`.

### Files
- `[NEW]` `data/stages/coastal_town_square/visual.glb` (copy of `coastal-town-square-gameplay/exports/visual.glb`)
- `[NEW]` `data/stages/coastal_town_square/collision.glb` (copy of `coastal-town-square-gameplay/exports/collision.glb`)
- `[NEW]` `data/stages/coastal_town_square/traversal.glb` (copy of `coastal-town-square-gameplay/exports/traversal.glb`)
- `[NEW]` `data/stages/coastal_town_square/stage.json`
- `[MODIFY]` `server/go.mod`, `server/go.sum`
- `[MODIFY]` `server/internal/config/config.go` (`GameConfig.DefaultStage` tag)
- `[MODIFY]` `server/internal/config/config_test.go`
- `[MODIFY]` `server/.env`, `server/.env.example` (`GAME_DEFAULT_STAGE`)
- `[DELETE]` `client/static/stages/coastal_town_square/visual.glb`

### Tasks
- [x] **0.1** Create `data/stages/coastal_town_square/` and copy verbatim `visual.glb` (`6,053,412 B`), `collision.glb` (`649,796 B`), and `traversal.glb` (`199,912 B`) from `coastal-town-square-gameplay/exports/`. Verify identical SHA-256 checksums against the source exports and leave `coastal-town-square-gameplay/` and `data/stages/coastal_town_square.blend` untouched.
- [x] **0.2** Author `data/stages/coastal_town_square/stage.json`:
  - `version: 1`, `id: "11111111-1111-4111-8111-111111111112"`, `slug: "coastal_town_square"`, `name: "Coastal Town Square"`.
  - `bounds`: `{ "min_x": -51.3, "max_x": 86.4, "min_z": -75.6, "max_z": 47.86 }`.
  - `visual_asset`: `"/api/stages/coastal_town_square/visual.glb"`.
  - `collision_asset`: `"collision.glb"` (relative to stage folder).
  - `traversal_asset`: `"traversal.glb"` (relative to stage folder).
  - `spawn_points` (exact Freelands Y-up positions & yaw degrees from `gameplay-markers.json`):
    - `default`: `(0.0, 3.0, -0.5)`, rotY `0`
    - `north_gate`: `(40.5, 0.0, 4.1)`, rotY `101.97`
    - `inn_entrance`: `(-14.6, 3.0, -7.6)`, rotY `-156`
    - `outfitter_entrance`: `(15.0, 3.0, -5.2)`, rotY `160`
    - `contemplation_hall_entrance`: `(8.8, 6.0, -24.5)`, rotY `-180`
  - `entities`:
    - `The Inn` (`...0002`, `/structures/buildings/inn/inn_building`, pos `(-19.17, 3.0, -13.23)`, rotY `24`) + parented `Inn Door` (`...0003`, `/structures/doors/wooden/inn_door`, local `(1.6, 0.0, 3.28)` → world `(-16.3742, 3.0, -10.8843)`, portal → `inn` / `entrance`).
    - `The Outfitter` (`...0006`, `/structures/buildings/outfitter/outfitter_building`, pos `(14.58, 3.0, -11.07)`, rotY `-20`) + parented `Outfitter Door` (`...0007`, `/structures/doors/wooden/inn_door`, local `(2.15, 0.0, 2.86)` → world `(15.6222, 3.0, -7.6471)`, portal → `outfitter` / `entrance`).
    - `Hall of Contemplation` (`...0008`, `/structures/buildings/contemplation_hall/contemplation_hall_building`, pos `(8.8, 6.0, -34.5)`, rotY `0`) + parented `Hall of Contemplation Door` (`...0009`, `/structures/doors/wooden/inn_door`, local `(0.0, 0.0, 6.77)` → world `(8.8, 6.0, -27.73)`, portal → `contemplation_hall` / `entrance`).
    - `Town Skirt's Forest Entrance` (`...0005`, `/structures/doors/wooden/inn_door`, pos `(44.145, 0.0, 3.375)`, rotY `101.97`, portal → `town_skirt_forest` / `default`).
    - `Town Guard` (`...0004`, `/characters/humanoids/guards/town_guard`, pos `(-4.8, 0.0, 19.0)`, rotY `-180`, `dialogue: { dialogue_id: "town_guard" }`).
    - `Town Informant` (`...0010`, `/characters/humanoids/informant/town_informant`, pos `(3.8, 3.0, -3.2)`, rotY `-90`).
  - Explicitly omit `MKR_Landmark_PlazaWell` and `MKR_Landmark_HarborGate`.
- [x] **0.3** Run `cd server && go get github.com/qmuntal/gltf` to add the glTF 2.0 dependency and update `go.mod` / `go.sum`.
- [x] **0.4** Update default stage from `town_square` to `coastal_town_square` in `server/internal/config/config.go`, `server/internal/config/config_test.go`, `server/.env`, and `server/.env.example`.
- [x] **0.5** Remove the duplicate copy `client/static/stages/coastal_town_square/visual.glb` (and empty parent dirs if any).

### Edge Cases / Pitfalls
- Verify parented door local offsets match `blender (x, y, z) -> freelands (x, z, -y)` sign flip on `Z` — after loading in Phase 1, assert `WorldTransform(doorID)` matches `gameplay-markers.json` within `1e-3 m`.
- Confirm `server/go.mod` compiles cleanly on Go `1.27.1` with `qmuntal/gltf`.
- Keep all existing flat `data/stages/*.json` files untouched so legacy tests continue loading them.

### Verification & Exit Criteria
- `sha256sum data/stages/coastal_town_square/*.glb coastal-town-square-gameplay/exports/*.glb` matches byte-for-byte.
- `cd server && go test ./internal/config/...` passes.
- `client/static/stages/coastal_town_square/visual.glb` no longer exists.

---

## Phase 1 — Folder-Based Stage Discovery & Explicit Min/Max Bounds (S1)

**Goal:** Teach `stage.LoadCatalog` to discover both folder stages (`data/stages/*/stage.json`) and deprecated flat stages (`data/stages/*.json`), and replace zero-origin `[0, Width] × [0, Height]` assumptions with explicit `StageBounds`.

### Files
- `[MODIFY]` `server/internal/game/stage/stage.go`
- `[MODIFY]` `server/internal/game/stage/loader.go`
- `[MODIFY]` `server/internal/game/systems/loot.go` (`:165-169`)
- `[MODIFY]` `server/internal/game/systems/ai.go` (`:369-375`)
- `[MODIFY]` `server/internal/game/stage/coastal_stage_contract_test.go`

### Tasks
- [x] **1.1** Add `StageBounds` in `server/internal/game/stage/stage.go`:
  - Fields: `MinX, MaxX, MinZ, MaxZ float64`.
  - Methods: `IsValid() bool` (`MinX < MaxX && MinZ < MaxZ`), `Clamp(pos Vec3) Vec3`, `Contains(pos Vec3) bool`, `Inset(margin float64) StageBounds` (clamps margin cleanly if narrower than half-span).
- [x] **1.2** Extend `Stage` struct with:
  - `Bounds StageBounds`
  - `VisualAsset string`
  - `AssetDir string`
  - `Collision *CollisionWorld` (nil for legacy stages)
  - `Traversal *TraversalWorld` (nil for legacy stages)
  - `NavGrid *NavGrid` (nil for legacy stages)
  - In `New(...)`: default `Bounds = StageBounds{MinX: 0, MaxX: float64(width), MinZ: 0, MaxZ: float64(height)}`.
  - Update `ClampPosition` and `IsInBounds` to delegate to `s.Bounds`.
- [x] **1.3** Update `server/internal/game/stage/loader.go`:
  - Add `StageBoundsData { MinX, MaxX, MinZ, MaxZ float64 }` and `TraversalSeamDef { Source, Destination string }` types.
  - Extend `StageFile` with optional `Bounds *StageBoundsData`, `VisualAsset string`, `CollisionAsset string`, `TraversalAsset string`, `TraversalSeams []TraversalSeamDef`.
  - Discover stage manifests from **both** `filepath.Join(dataDir, "stages", "*", "stage.json")` and `filepath.Join(dataDir, "stages", "*.json")`, sorted deterministically; continue rejecting duplicate `slug` or `id`.
  - Validation rule in `loadStageFile`: require **either** valid `sf.Bounds` (`MinX < MaxX && MinZ < MaxZ`) **or** `sf.Width > 0 && sf.Height > 0`. When `sf.Bounds != nil`, set `stage.Bounds` directly and derive `Width = float32(MaxX - MinX)`, `Height = float32(MaxZ - MinZ)`.
  - Store `stage.AssetDir = filepath.Dir(path)` and `stage.VisualAsset = sf.VisualAsset`.
  - Resolve `CollisionAsset` and `TraversalAsset` relative to `stage.AssetDir` (rejecting path traversal escaping `stage.AssetDir`).
- [x] **1.4** Update `systems/loot.go:165-169` to clamp `bagPos` against `s.Bounds.Inset(0.5)` instead of `[0.5, s.Width-0.5]`. Update `systems/ai.go:369-375` (`randomDestination`) to sample `X ∈ [s.Bounds.MinX, s.Bounds.MaxX]` and `Z ∈ [s.Bounds.MinZ, s.Bounds.MaxZ]`.
- [x] **1.5** Update `coastal_stage_contract_test.go`:
  - Assert `stage.LoadCatalog` discovers `coastal_town_square` alongside legacy stages.
  - Assert `WorldTransform` for `Inn Door`, `Outfitter Door`, and `Hall of Contemplation Door` matches `gameplay-markers.json` within `1e-3 m`.
  - Implement `TestCoastalStage_S1_ExplicitMinMaxBounds` (negative spawns `(-14.6, 3, -7.6)` and `(8.8, 6, -24.5)` satisfy `IsInBounds == true` and survive `ClampPosition` unchanged; out-of-bounds clamps to `[-51.3, 86.4] × [-75.6, 47.86]`).

### Edge Cases / Pitfalls
- Legacy callers constructing `stage.New(..., 0, 0, ...)` (if any) must keep old behavior where `Width <= 0` / `Height <= 0` skips clamping (`if s.Bounds.IsValid()` guard).
- Do not double-load any folder that happens to contain both `stage.json` and another `.json` (only match `stages/*.json` at top level and `stages/*/stage.json` one level deep).

### Verification & Exit Criteria
- `cd server && go test -v -run "TestCoastalStage_S1|TestCoastalTownSquare" ./internal/game/stage/...` passes.
- `cd server && go test ./internal/game/...` passes (all legacy stages unaffected).

---

## Phase 2 — glTF Static Collision World (S2)

**Goal:** Load `collision.glb` via `github.com/qmuntal/gltf` into a fast, unit-tested `CollisionWorld` supporting rotated OBBs and vertical cylinders.

### Files
- `[NEW]` `server/internal/game/stage/collision.go`
- `[NEW]` `server/internal/game/stage/collision_test.go`
- `[MODIFY]` `server/internal/game/stage/loader.go` (wire `LoadCollisionGLB`)

### Tasks
- [x] **2.1** Create `server/internal/game/stage/collision.go` with:
  - `CollisionShape` enum (`ShapeBox`, `ShapeCylinder`).
  - `StaticCollider` struct: `Name`, `Kind`, `Shape`, `WorldPos Vec3`, `Rotation Quat`, `InvRotation Quat`, `LocalCenter Vec3`, `HalfExtents Vec3` (box), `Radius`, `MinY`, `MaxY` (cylinder), and world XZ AABB (`MinX, MaxX, MinZ, MaxZ`).
  - `CollisionWorld` struct: `Colliders []StaticCollider` (and optional `4.0 m` XZ spatial hash bucket map if helpful; with `390` primitives, AABB broadphase or simple grid is both `< 5 µs`).
- [x] **2.2** Implement `LoadCollisionGLB(path string) (*CollisionWorld, error)`:
  - Call `gltf.Open(path)` and iterate `doc.Nodes` with `node.Mesh != nil`.
  - Read `extras := node.Extras.(map[string]any)`: require `freelands_shape` (`"box"` or `"cylinder"`), read `freelands_collision_kind`. Fail load on missing/unknown shape.
  - Extract TRS (`node.TranslationOrDefault()`, `node.RotationOrDefault()`, `node.ScaleOrDefault()`).
  - Read local `POSITION` accessor via `modeler.ReadPosition(doc, doc.Accessors[posIdx], nil)` (or accessor `Min`/`Max` fallback validated against positions) to compute exact local bounds × scale.
  - For `box`: compute `LocalCenter`, `HalfExtents`, `InvRotation`, and rotated world XZ AABB from the 8 corners (note: `174` of `390` nodes are rotated!).
  - For `cylinder`: compute world `Center`, `Radius = 0.5 * max(sizeX, sizeZ)`, `MinY`, `MaxY`, and world XZ AABB.
- [x] **2.3** Implement `(*CollisionWorld) CheckCylinder(pos Vec3, radius, height float64) (blocked bool, pushNormal Vec3)`:
  - Vertical overlap uses foot clearance: collider overlaps iff `colMaxY > pos.Y + 0.15 && colMinY < pos.Y + height`. This prevents actors standing on Tier 2 (`Y = 3.0`) or Tier 3 (`Y = 6.0`) from self-colliding against retaining walls whose top sits at `3.0` or `6.0`.
  - Skip collider immediately if world XZ AABB expanded by `radius` misses `(pos.X, pos.Z)`.
  - For `box` (OBB): transform `(pos - worldOrigin)` by `InvRotation`, subtract `LocalCenter`, clamp local `(x, z)` to `[-HalfExtents.X, +HalfExtents.X] × [-HalfExtents.Z, +HalfExtents.Z]`, test squared distance `< radius*radius`; rotate separation vector back via `Rotation`.
  - For `cylinder`: test `(dx*dx + dz*dz) < (radius + col.Radius)^2`, return normalized horizontal vector `(dx, 0, dz)`.
- [x] **2.4** Implement `(*CollisionWorld) SegmentClear(a, b Vec3, radius, height float64) bool` by substepping `<= 0.25 m` along segment `a → b` (including endpoints).
- [x] **2.5** Wire `LoadCollisionGLB` into `loadStageFile` when `sf.CollisionAsset != ""` and write `collision_test.go`:
  - Assert `201` boxes + `189` cylinders (`390` total).
  - Assert blocked: Inn main wall, Outfitter main wall, Hall Nave, Plaza Well, retaining walls, outer city walls, tree trunks, water boundaries.
  - Assert open: all `5` spawn points, `MKR_Door_Inn`, `MKR_Door_Outfitter`, `MKR_Door_HallOfContemplation`, `MKR_NPC_TownGuard`, `MKR_NPC_TownInformant`, Harbor Gate archway, East Forest Gate archway, Inn porch, Stables floor, Blacksmith floor.
  - Assert zero false self-collision standing on Tier 2 (`Y = 3.0`) and Tier 3 (`Y = 6.0`) right next to retaining walls.

### Edge Cases / Pitfalls
- glTF quaternion ordering is `[x, y, z, w]`, matching `stage.Quat{X, Y, Z, W}` directly.
- Verify no collider has non-zero `pitch`/`roll` — if any box has X/Z tilt, check full 3D vertical bounds via its transformed 8 corners so `colMinY`/`colMaxY` are exact.
- Guard `CheckCylinder` when `pos` sits *exactly* at an OBB center (`dist == 0`) by choosing the shortest-axis exit normal instead of returning a zero vector.

### Verification & Exit Criteria
- `cd server && go test -v -run "TestCollision" ./internal/game/stage/...` passes.

---

## Phase 3 — glTF Traversal Surfaces & Exact Seam Graph (S3a)

**Goal:** Load `traversal.glb` via `github.com/qmuntal/gltf` into indexed walkable surfaces with barycentric height sampling and exact `1 mm` shared-vertex seam derivation.

### Files
- `[NEW]` `server/internal/game/stage/traversal.go`
- `[NEW]` `server/internal/game/stage/traversal_test.go`
- `[MODIFY]` `server/internal/game/stage/loader.go` (wire `LoadTraversalGLB`)

### Tasks
- [x] **3.1** Create `server/internal/game/stage/traversal.go`:
  - `Tri3 { A, B, C Vec3 }` with precomputed XZ bounding box.
  - `TraversalSurface { ID int; Name string; SurfaceType string; Triangles []Tri3; MinX, MaxX, MinZ, MaxZ float64; cellSize float64; grid map[gridKey][]int }`.
  - `TraversalSeam { SurfaceA, SurfaceB int; P0, P1 Vec3 }`.
  - `TraversalWorld { Surfaces []TraversalSurface; Seams []TraversalSeam; byName map[string]int; seamsBySurf map[int][]int }`.
- [x] **3.2** Implement `LoadTraversalGLB(path string, declaredSeams []TraversalSeamDef) (*TraversalWorld, error)`:
  - Parse `doc.Nodes` via `gltf.Open(path)`.
  - Read `extras["freelands_walkable"]` (skip or reject non-walkable nodes) and `extras["freelands_surface_type"]`.
  - Read positions via `modeler.ReadPosition` and indices via `modeler.ReadIndices` (handles both `uint16` and `uint32`).
  - Transform vertices by node TRS into world space; build `Triangles` (reject degenerate triangles with near-zero XZ area).
  - Build `4.0 m` uniform 2D XZ spatial grid inserting each triangle index into all cells overlapping its XZ AABB (fast O(1) lookup even on `TRV_Tier1_Ground`'s `2,937` triangles).
- [x] **3.3** Implement exact 2D barycentric sampling:
  - `(*TraversalWorld) SampleSurface(surfaceID int, x, z float64) (y float64, ok bool)` (queries spatial grid cell; tolerance `1e-4` on barycentric coords `u, v >= -eps && u+v <= 1+eps`).
  - `(*TraversalWorld) ResolvePoint(x, z float64, preferY *float64, maxYDelta float64) (surfaceID int, y float64, ok bool)` — if `preferY != nil`, picks the surface hit minimizing `|y - *preferY|` within `maxYDelta`; if `preferY == nil`, returns highest walkable surface at `(x, z)` (only used when no vertical context exists).
  - `(*TraversalWorld) SegmentOnSurface(surfaceID int, ax, az, bx, bz float64) bool` — substeps `<= 0.25 m` verifying every sample lies on `surfaceID` (used by A* string-pulling).
- [x] **3.4** Implement automatic exact `1 mm` shared-vertex seam extraction:
  - Quantize every vertex `(round(x*1000), round(y*1000), round(z*1000))` to `quantVert`.
  - Build per-surface edge sets (`min(v0, v1), max(v0, v1)`) or collect shared quantized vertices between each unordered pair `(i, j)`.
  - Whenever two surfaces share `>= 2` quantized vertices, construct a `TraversalSeam` from the shared boundary segment(s) `(P0, P1)` (**never** infer seams by distance).
  - If `declaredSeams` in `stage.json` is non-empty: keep **only** declared pairs, and return a load error if any declared pair has no exact `1 mm` shared edge.
- [x] **3.5** Write `traversal_test.go`:
  - Assert `8` surfaces loaded, `0` degenerate errors, expected triangle counts (`TRV_Tier1_Ground`: `2937`, `TRV_West_Wagon_Ramp`: `40`, etc.).
  - Assert auto-derived seams contain **exactly** the `8` pairs documented in `gameplay-markers.json`.
  - Assert `0` seams between `TRV_NW_Terrace_Ledge` (`3 m`) and `TRV_Tier3_HighTerrace` (`6 m`), and `0` side seams between `TRV_West_Wagon_Ramp` and `TRV_Tier1_Ground`.
  - Assert all `16` markers resolve onto their documented traversal surface with `|Δy| <= 0.001 m`.
  - Assert `declaredSeams` override filters correctly and rejects a bogus pair like `TRV_NW_Terrace_Ledge <-> TRV_Tier3_HighTerrace`.

### Edge Cases / Pitfalls
- `TRV_Tier1_Ground` has `7,043` raw vertices in glTF (unshared split normals), so deduplicating via `1 mm` quantized keys is essential before matching shared edges.
- `TRV_Harbor_Quay_And_Pier` transitions from `0.0 m` (gate threshold) down to `-0.40 m` (quay/pier) — verify seam extraction preserves the full `(-11.475, 0, 25.245) <-> (-4.725, 0, 25.245)` edge.

### Verification & Exit Criteria
- `cd server && go test -v -run "TestTraversal" ./internal/game/stage/...` passes.

---

## Phase 4 — Multi-Layer NavGrid, A* Pathfinding & Movement System (S3b)

**Goal:** Build the runtime `0.5 m` multi-layer `NavGrid` over `TraversalWorld` + `CollisionWorld`, implement binary-heap A* with string-pulling, and integrate it into `Movement.Move` / `Movement.Tick` while keeping legacy stages unchanged.

### Files
- `[NEW]` `server/internal/game/stage/navgrid.go`
- `[NEW]` `server/internal/game/stage/navgrid_test.go`
- `[MODIFY]` `server/internal/game/stage/components.go` (`TraversalSurfaceComponent`, `Waypoint`, `MovementComponent`)
- `[MODIFY]` `server/internal/game/stage/stage.go` (`AddPlayer`, `RespawnPlayer` attach/snap `TraversalSurfaceComponent`)
- `[MODIFY]` `server/internal/game/stage/loader.go` (build `stage.NavGrid` after loading collision + traversal)
- `[MODIFY]` `server/internal/game/systems/movement.go`
- `[NEW]` `server/internal/game/systems/movement_coastal_test.go`

### Tasks
- [x] **4.1** Create `server/internal/game/stage/navgrid.go` constants & data structures:
  - `NavCellSize = 0.5`, `DefaultActorRadius = 0.35`, `DefaultActorHeight = 1.8`, `DefaultSnapRadius = 3.0`.
  - `NavNode { SurfaceID, GX, GZ int }`.
  - `surfaceGrid`: `SurfaceID`, `MinX, MinZ`, `Cols, Rows int`, `Walkable []bool`, `Y []float32`, `SeamLinks map[int][]NavNode` (mapping cell linear index → neighbor nodes across explicit seams).
  - Allocate and rasterize each surface: cell center `(cx, cz)` is walkable iff `Traversal.SampleSurface(surfID, cx, cz)` succeeds AND `(Collision == nil || !Collision.CheckCylinder(Vec3{cx, cy, cz}, actorRadius, actorHeight))`.
- [x] **4.2** Build seam portal links strictly from `Traversal.Seams`:
  - Sample points every `0.25 m` along each seam segment `(P0, P1)`.
  - At each sample point, find the nearest walkable cell on `SurfaceA` and `SurfaceB` within `<= 0.75 m` horizontally (handles minor `0.5 m` cell-center quantization offset across angled seams like `TRV_West_Wagon_Ramp`!).
  - Add bidirectional edges in `SeamLinks` with portal crossing point recorded so A* transitions cleanly across the exact seam segment.
- [x] **4.3** Implement `(*NavGrid) FindNearestWalkable(x, z float64, preferY *float64, maxRadius float64) (node NavNode, pos Vec3, ok bool)`:
  - Search all surfaces whose XZ AABB expanded by `maxRadius` covers `(x, z)`.
  - Scan cells within `maxRadius`, rejecting unwalkable cells.
  - Score candidate by `hypot(cx-x, cz-z) + yPenalty` (when `preferY != nil`, add e.g. `2.0 * abs(cy - *preferY)` so clicking a building wall on Tier 2 snaps to Tier 2 instead of Tier 1 behind a retaining wall).
- [x] **4.4** Implement `(*NavGrid) FindPath(startPos Vec3, startSurfaceID int, goalX, goalZ float64, goalPreferY *float64) ([]Waypoint, error)`:
  - Snap start to nearest walkable node on `startSurfaceID` (fallback: `FindNearestWalkable` within `1.5 m`).
  - Snap goal using `FindNearestWalkable(goalX, goalZ, goalPreferY, DefaultSnapRadius)`; return `ErrCannotMove` if none exists.
  - If start == goal, return direct single waypoint (if segment clear on same surface).
  - Run `container/heap` A* over `NavNode`:
    - Intra-surface 8-neighbors: forbid diagonal moves if either adjacent cardinal cell is unwalkable (prevents corner-cutting into building walls or off stairs).
    - Cross-surface neighbors from `SeamLinks` only.
    - Step cost: 3D Euclidean distance; heuristic: 3D Euclidean distance to goal.
  - Apply **line-of-sight string-pulling**: within each contiguous run of same-surface waypoints, greedily skip intermediate cells whenever `Traversal.SegmentOnSurface` AND `Collision.SegmentClear` both pass. Always preserve seam crossing endpoints so surface transitions and elevation changes remain exact.
  - Also ensure the final destination snaps to the exact clicked `(goalX, goalY, goalZ)` when the exact point is walkable (so clicking open ground lands precisely under the cursor instead of snapping to cell center).
- [x] **4.5** Update `components.go` and `stage.go`:
  - Add runtime-only `TraversalSurfaceComponent { SurfaceID int }` (not replicated over wire).
  - Add `Waypoint { Pos Vec3; SurfaceID int }` and `Waypoints []Waypoint` on `MovementComponent` (keep legacy `Path []Vec3` untouched for non-navgrid stages).
  - In `AddPlayer` and `RespawnPlayer`: if `s.Traversal != nil`, resolve spawn surface + exact `Y` and set `TraversalSurfaceComponent`.
- [x] **4.6** Update `systems/movement.go`:
  - Change signature to `Move(s *stage.Stage, entityID stage.EntityID, x, z float64, targetY *float64) error`.
  - Legacy branch (`s.NavGrid == nil`): preserve exact existing straight-line clamped path behavior.
  - NavGrid branch: resolve entity's current surface (lazily attaching `TraversalSurfaceComponent` if missing), call `s.NavGrid.FindPath(...)`, store `mc.Waypoints` and `mc.NextWaypoint = 0` (return `stage.ErrCannotMove` if no path).
  - In `Tick`: for `NavGrid` stages, follow `mc.Waypoints` in `<= 0.25 m` substeps, updating `tr.Position.Y` from `s.Traversal.SampleSurface(wp.SurfaceID, x, z)` (with fallback to linear interpolation along waypoint) and updating `TraversalSurfaceComponent.SurfaceID` when crossing a waypoint onto a new surface.
- [x] **4.7** Write `navgrid_test.go` and `systems/movement_coastal_test.go`:
  - Measure navgrid build time (target `< 250 ms` at startup) and assert walkable cell counts per surface (`> 0` on all `8` surfaces).
  - Route tests:
    - Tier 1 (`-4.8, 0, 19`) → Tier 2 (`0, 3, -0.5`) via Central Stairs or West Wagon Ramp (`Y` climbs `0 → 3`).
    - Tier 2 (`0, 3, -0.5`) → Tier 3 (`8.8, 6, -24.5`) via Grand Stairs (`Y` climbs `3 → 6`).
    - Tier 1 → Harbor Quay & Pier (`-8.1, -0.4, 34`) through open Harbor Gate archway (`Y: 0 → -0.4`).
    - Tier 1 → East Forest Gate (`40.5, 0, 4.1`) through open archway.
    - Path around `The Inn` and `Plaza Well` without clipping any collider along any substep.
    - Click inside `The Inn` snaps to nearest walkable porch/doorway cell within `3.0 m`.
    - Click far in the ocean `( -40, 0, 40 )` returns `ErrCannotMove`.
    - Direct step validation confirms `TRV_NW_Terrace_Ledge` (`3 m`) routes via `Tier2 → Grand Stairs → Tier3` (never jumping straight across the `3 m` retaining wall).

### Edge Cases / Pitfalls
- **Diagonal seam alignment:** `TRV_West_Wagon_Ramp` is angled; ensure the `0.25 m` seam sampler + `0.75 m` cell link radius creates at least `4` continuous linked cells across the full ramp width at both `t = 0` and `t = 1`.
- **Spawn snapping inside thin gaps:** Verify all `5` spawn points and both NPC spawns (`Town Guard`, `Town Informant`) are directly walkable on the `0.5 m` navgrid (not clipped by `0.35 m` radius padding near stair railings or door thresholds).
- **Existing `Move()` callers in tests:** Pass `nil` for `targetY` in existing server tests (or add a tiny helper / keep `MoveXZ`? Better to update the few call sites cleanly to pass `nil`).

### Verification & Exit Criteria
- `cd server && go test -v -run "TestNavGrid|TestMovementCoastal" ./internal/game/...` passes.
- Full `cd server && go test ./internal/game/systems/...` passes with zero regressions.

---

## Phase 5 — Elevation-Aware Gameplay Systems (S4)

**Goal:** Eliminate silent `Y = 0` assumptions and prevent cross-tier interactions, combat, contemplation, or loot merging through vertical retaining walls.

### Files
- `[MODIFY]` `server/internal/game/stage/stage.go` (`ResolveInteractable`, `IsAtPlaceOfContemplation`)
- `[MODIFY]` `server/internal/game/systems/attack.go` (`Attack.Attack`, `Attack.Tick`)
- `[MODIFY]` `server/internal/game/systems/loot.go` (`GenerateForCreature`, `DropFromInventory`)
- `[MODIFY]` `server/internal/game/systems/ai.go` (`Tick`, `fleeDestination`, `randomDestination`)
- `[NEW]` `server/internal/game/systems/elevation_test.go`

### Tasks
- [x] **5.1** Add `const MaxInteractElevationDelta = 2.0` in `stage/stage.go`. Reject with `ErrOutOfRange` in `ResolveInteractable` when `math.Abs(targetTr.Position.Y - actorTr.Position.Y) > MaxInteractElevationDelta`. Add the same vertical check in `IsAtPlaceOfContemplation`.
- [x] **5.2** In `systems/attack.go`: add `math.Abs(targetTr.Position.Y - attackerTr.Position.Y) > stage.MaxInteractElevationDelta` check in `Attack.Attack` and `Attack.Tick`. When chasing on a `NavGrid` stage, route via `s.NavGrid.FindPath` instead of straight-line `ClampPosition`.
- [x] **5.3** In `systems/loot.go`: remove `dropPos.Y = 0` in `DropFromInventory` (keep actor's `tr.Position.Y`), add `math.Abs(bagTr.Position.Y - dropPos.Y) <= 1.5` when merging into an existing loot bag, and sample traversal surface height (when `s.Traversal != nil`) in `GenerateForCreature` after applying the `(0.65, 0.45)` offset.
- [x] **5.4** In `systems/ai.go`: preserve `selfTr.Position.Y` on wander destinations; when `s.NavGrid != nil`, validate/route wander, flee, and return destinations through `s.NavGrid.FindPath` instead of raw `ClampPosition` straight lines.
- [x] **5.5** Write `systems/elevation_test.go`:
  - Tier 1 (`Y = 0`) cannot `ResolveInteractable` or `Attack` an entity directly above on Tier 2 (`Y = 3`), even when XZ distance is `< 1.0 m`.
  - Tier 2 (`Y = 3`) cannot interact with Tier 3 (`Y = 6`) through the retaining wall.
  - Loot dropped on Tier 2 stays at `Y = 3.0`; loot dropped on Tier 3 stays at `Y = 6.0`; two bags at the same XZ with `3.0 m` vertical separation do NOT merge.

### Edge Cases / Pitfalls
- Legacy flat stages all have `Y = 0`, so `|Δy| = 0 <= 2.0` has zero effect on existing behavior.
- In `attack.go` chase mode, re-path only when the target moves `> 0.5 m` (or path is empty) to avoid re-running A* every 50 ms tick.

### Verification & Exit Criteria
- `cd server && go test -v -run "TestElevation" ./internal/game/systems/...` passes.

---

## Phase 6 — Wire Protocol, HTTP Visual Asset Endpoint & Stage-Load Sync (S5)

**Goal:** Serve `visual.glb` directly from `data/stages/{slug}/visual.glb`, thread optional `y` hints on `player.move`, and emit optional `stage_slug`, `bounds`, and `visual_asset` on `stage.load`.

### Files
- `[MODIFY]` `server/internal/protocol/payloads.go`
- `[MODIFY]` `server/internal/game/events/events.go`
- `[MODIFY]` `server/internal/game/router.go`
- `[MODIFY]` `server/internal/game/lifecycle.go`
- `[MODIFY]` `server/internal/game/transitions.go`
- `[MODIFY]` `server/internal/network/game_adapter.go`
- `[MODIFY]` `server/internal/network/network.go`
- `[NEW]` `server/internal/network/stage_assets_handler.go`
- `[NEW]` `server/internal/network/stage_assets_test.go`
- `[MODIFY]` `server/cmd/server/main.go` (pass `DataDir: cfg.DataDir` to `network.Options`)
- `[MODIFY]` `docs/NETWORK_PROTOCOL.md`, `docs/protocol-fixtures/valid.json`

### Tasks
- [ ] **6.1** Update `server/internal/protocol/payloads.go`:
  - Add `Y *float64` (`json:"y,omitempty"`) to `MoveRequestPayload`; validate finite (`!IsNaN && !IsInf`) when non-nil.
  - Add `StageBoundsPayload { MinX, MaxX, MinZ, MaxZ float64 }` (`json:"min_x"` .. `"max_z"`).
  - Add optional `omitempty` `StageSlug string`, `Bounds *StageBoundsPayload`, `VisualAsset string` to `LoadStagePayload`.
- [ ] **6.2** Thread events & adapter:
  - Add `Y *float64` to `gameevents.MoveRequested`, decode in `game_adapter.go`, pass `evt.Y` into `r.movement.Move(...)` in `router.go`.
  - Add `StageSlug string`, `Bounds *StageBoundsView`, `VisualAsset string` to `gameevents.StageLoadAssigned`.
  - Add shared helper `buildStageLoadAssigned(sessionID uuid.UUID, s *stage.Stage) gameevents.StageLoadAssigned` and use it in both `lifecycle.go` and `transitions.go`.
  - Encode optional fields in `game_adapter.go` (omit when empty/nil so legacy `stage.load` wire payloads remain byte-compatible).
- [ ] **6.3** Create `server/internal/network/stage_assets_handler.go` and register route in `network.go`:
  - Add `DataDir string` to `network.Options`; pass `cfg.DataDir` from `server/cmd/server/main.go`.
  - Register `GET {apiPrefix}/stages/{slug}/visual.glb` wrapped with `loggingMiddleware` (inside existing `corsMiddleware` so Vite `:5173` fetches from Go `:4321` cleanly).
  - Validate `slug` against `^[a-z0-9_-]+$` (reject dots, slashes, encoded traversal).
  - Resolve `stage.ResolveDataDir(dataDir)` → `filepath.Join(resolved, "stages", slug, "visual.glb")`. Verify file exists and is a regular file (not a directory/symlink escape).
  - Respond with `Content-Type: model/gltf-binary` and `Cache-Control: public, max-age=3600` via `http.ServeFile`. Return `404` if missing, `400` on invalid slug.
  - **Strict allowlist:** only `/visual.glb` is routed; `collision.glb`, `traversal.glb`, and `stage.json` are never exposed over HTTP.
- [ ] **6.4** Update `docs/NETWORK_PROTOCOL.md` (document optional `stage.load` fields, optional `player.move.y`, and `GET /api/stages/{slug}/visual.glb`). Add optional-metadata example fixture to `docs/protocol-fixtures/valid.json` (keeping legacy `stage_load` fixture intact).
- [ ] **6.5** Write `server/internal/network/stage_assets_test.go`:
  - `GET /api/stages/coastal_town_square/visual.glb` returns `200`, `model/gltf-binary`, exact `6,053,412` bytes, and `glTF` v2 magic header.
  - `GET /api/stages/unknown_stage/visual.glb` returns `404`.
  - `GET /api/stages/../town_square/visual.glb`, `collision.glb`, `traversal.glb`, and `stage.json` return `400`/`404`.

### Edge Cases / Pitfalls
- Ensure `corsMiddleware` allows `GET` requests from the Vite dev server origin (`http://localhost:5173`) to `http://localhost:4321/api/stages/coastal_town_square/visual.glb` — `GLTFLoader` uses `fetch` with CORS.
- `network.New(...)` in existing tests may omit `DataDir`; handle empty `DataDir` gracefully by returning `404` rather than panicking.

### Verification & Exit Criteria
- `cd server && go test -v ./internal/network/... ./internal/app/...` passes.

---

## Phase 7 — Client Protocol, Asset URL Resolution & Elevation Polish

**Goal:** Connect the already-built client integration to the Go server's HTTP visual endpoint, send optional click `y` hints, and match server vertical interaction range checks.

### Files
- `[MODIFY]` `client/src/lib/protocol/types.ts` (`MoveRequestPayload`)
- `[MODIFY]` `client/src/lib/net/connection.ts` (`sendMove`)
- `[MODIFY]` `client/src/lib/game/world-state.svelte.ts` (`move`)
- `[MODIFY]` `client/src/lib/game/StageScene.svelte` (`inRangeIds`, `nearestInteractableId`, `onMove` signature)
- `[MODIFY]` `client/src/lib/game/StageCanvas.svelte` (`onMove` signature)
- `[MODIFY]` `client/src/lib/game/stage-registry.ts` (resolve `/api/...` against `PUBLIC_API_URL`)
- `[MODIFY]` `client/src/lib/game/stage-registry.spec.ts`
- `[MODIFY]` `client/src/lib/game/authored-stage.svelte.spec.ts`
- `[MODIFY]` `client/src/lib/protocol/protocol.spec.ts`

### Tasks
- [ ] **7.1** Add optional `y?: number` to `MoveRequestPayload`, `GameConnection.sendMove(x, z, y?)` (omit `y` key when undefined), and `WorldController.move(x, z, y?)`.
- [ ] **7.2** Update `StageScene.svelte` & `StageCanvas.svelte`:
  - Change `onMove` prop type to `(x: number, z: number, y?: number) => void`.
  - Pass raycast `Number(py.toFixed(2))` from `dispatchGroundMove` (and `target.position.y` when approaching entities).
  - Add `Math.abs(localEntity.position.y - e.position.y) <= 2.0` to both `inRangeIds` and `nearestInteractableId` so client hover/in-range rings match server S4 vertical limits.
- [ ] **7.3** Update `client/src/lib/game/stage-registry.ts`:
  - Import `PUBLIC_API_URL` from `$app/env/public`.
  - Add helper `resolveVisualAssetUrl(raw: string | undefined, apiBaseUrl = PUBLIC_API_URL): string | undefined`: if `raw` starts with `/api/`, resolve origin from `apiBaseUrl` (`new URL(raw, new URL(apiBaseUrl).origin).toString()`), otherwise pass through absolute URLs or static paths unchanged.
  - Set `COASTAL_TOWN_SQUARE_CONFIG.visualAssetUrl` to `resolveVisualAssetUrl('/api/stages/coastal_town_square/visual.glb')`.
  - Keep unit tests pure by letting `resolveStagePresentation` accept an optional `apiBaseUrl` (defaulting cleanly in Node/Vitest if `$app/env/public` needs mocking or fallback).
- [ ] **7.4** Update `stage-registry.spec.ts` for `/api/stages/coastal_town_square/visual.glb` resolution and `protocol.spec.ts` for `player.move` with optional `y`.
- [ ] **7.5** Update `authored-stage.svelte.spec.ts` so the Chromium WebGL test can load `visual.glb` after removing `client/static/stages/coastal_town_square/visual.glb` (e.g., serving `data/stages/coastal_town_square/visual.glb` via a tiny Vite test middleware or fetching from a running server URL, without leaving any duplicate copy in `client/static/`).

### Edge Cases / Pitfalls
- Verify `PUBLIC_API_URL` in `$app/env/public` works cleanly under `pnpm check`, `vitest --project server`, and `pnpm build` (remember SvelteKit client env modules may differ in Node unit tests — wrap or pass `apiBaseUrl` cleanly!).
- When clicking an entity in `StageScene.svelte`, ensure `ApproachController` still sends `target.position.y` when initiating approach moves.

### Verification & Exit Criteria
- `cd client && pnpm check && pnpm exec vitest run --project server && pnpm lint && pnpm build` passes with zero errors/warnings.
- Chromium WebGL test (`authored-stage.svelte.spec.ts`) passes against the single-source `visual.glb`.

---

## Phase 8 — End-to-End Verification & Live Playtest

**Goal:** Prove Coastal Town Square works authoritatively end-to-end in the live game and record honest verified results.

### Files
- `[MODIFY]` `server/internal/game/stage/coastal_stage_contract_test.go` (unskip & finish S1–S5)
- `[MODIFY]` `docs/stages/coastal-town-square-integration.md` (Section 7 live results)
- `[NEW]` walkthrough artifact (`walkthrough.md`)

### Tasks
- [ ] **8.1** Unskip and fully implement all 5 contract tests (`TestCoastalStage_S1_ExplicitMinMaxBounds` through `TestCoastalStage_S5_StageLoadMetadata`) in `coastal_stage_contract_test.go`.
- [ ] **8.2** Run full automated test gates:
  - `cd server && go test -race ./...`
  - `cd client && pnpm check && pnpm exec vitest run --project server && pnpm lint && pnpm build`
  - Chromium WebGL test (`authored-stage.svelte.spec.ts`)
  - Verify `data/stages/coastal_town_square.blend` and `coastal-town-square-gameplay/` SHA-256 unchanged.
- [ ] **8.3** Live end-to-end playtest (start `cd server && go run ./cmd/server` + `cd client && pnpm dev`, open in browser):
  - Confirm `GET /api/stages/coastal_town_square/visual.glb` loads cleanly (`200`, `model/gltf-binary`, CORS OK).
  - Confirm character spawns on Tier 2 Plaza at `(0, 3, -0.5)` facing the covered well, with no duplicate procedural boxes over The Inn, Outfitter, or Hall of Contemplation.
  - Confirm `Town Informant` (`3.8, 3, -3.2`) and `Town Guard` (`-4.8, 0, 19`) appear and dialogue works.
  - Verify click-to-move A* routing:
    - Tier 2 → Tier 3 (climbs **Grand Stairs**, `Y: 3 → 6 m`, move ring renders at `y = 6.06`).
    - Tier 2 → Tier 1 (descends **Central Stairs** or **West Wagon Ramp**, `Y: 3 → 0 m`).
    - Tier 1 → **Harbor Quay & Pier** through open Harbor Gate archway (`Y: 0 → -0.4 m`).
    - Tier 1 → **East Forest Gate** through open archway.
    - Clicking behind The Inn / Plaza Well routes around obstacles cleanly.
    - Clicking a wall snaps to the nearest walkable doorway/porch cell within `3.0 m`.
    - Clicking the ocean plane is filtered client-side and rejected server-side.
  - Verify clicking **Inn Door**, **Outfitter Door**, **Hall of Contemplation Door**, or **East Forest Gate** transitions cleanly to the destination stage.
  - Verify legacy `town_square` stage still loads if invoked with `--default-stage town_square`.
- [ ] **8.4** Update Section 7 of `docs/stages/coastal-town-square-integration.md` with exact command outputs and live playtest observations, and write the final walkthrough summary.

### Exit Criteria
- All automated Go + client checks pass (including `-race`).
- Live playtest confirms rendering, spawning, collision blocking, multi-elevation A* pathfinding, NPC dialogue, and portal doors work end-to-end.

---

## Risk Register & Mitigations

| Risk | Impact | Mitigation |
|---|---|---|
| `0.5 m` navgrid cell offset leaves a gap across angled `TRV_West_Wagon_Ramp` seams | Player cannot climb ramp via A* | Sample seam segments every `0.25 m` and link walkable cells on both surfaces within `<= 0.75 m`; assert `>= 4` linked portal cells in `navgrid_test.go`. |
| Retaining wall collision blocks actors standing on Tier 2 (`Y = 3`) or Tier 3 (`Y = 6`) | Actors stuck near railings/stairs | Apply `+0.15 m` vertical foot clearance in `CheckCylinder` (`colMaxY > pos.Y + 0.15`) and assert zero false self-collisions in `collision_test.go`. |
| Diagonal A* steps clip building corners | Path enters wall collider | Disallow diagonal intra-surface steps whenever either adjacent cardinal cell is unwalkable; string-pulling double-checks `Collision.SegmentClear` at `<= 0.25 m` substeps. |
| `TRV_Tier1_Ground` (`2,937` tris) makes navgrid rasterization slow at startup | Startup lag | `4.0 m` uniform XZ spatial grid gives O(1) triangle lookup; verify build time stays `< 250 ms` in `navgrid_test.go`. |
| Cross-origin fetch of `visual.glb` (`:5173 → :4321`) fails CORS | Blank 3D stage in dev | Register `GET /api/stages/{slug}/visual.glb` inside the existing `corsMiddleware` and verify `Access-Control-Allow-Origin` in `stage_assets_test.go`. |
| Deleting `client/static/stages/coastal_town_square/visual.glb` breaks standalone browser WebGL test | Test regression | Update `authored-stage.svelte.spec.ts` to read from `data/stages/coastal_town_square/visual.glb` via Vite test middleware without restoring a duplicate static copy. |
| Deprecated flat `data/stages/*.json` tests break if `town_square.json` is altered | Unnecessary churn in ~30 legacy tests | Keep all deprecated flat JSONs untouched for now; switch default stage to `coastal_town_square` and add dedicated Coastal Town Square tests. |
| Server `movement.go` `Move()` signature change (`targetY *float64`) touches existing test call sites | Compile error in old tests | Pass `nil` for `targetY` at existing `Move()` call sites (minimal, mechanical change). |
