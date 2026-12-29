# Coastal Town Expansion — Pass 2: Construction & Production Geometry Report

Implementation of the approved [Pass 1 Urban Layout Proposal](./urban-layout-proposal.md) inside the Freelands Coastal Town production stage package ([`data/stages/coastal_town_square/`](../../../data/stages/coastal_town_square/)).

- **Original source backup (verified untouched):** [`backup/coastal_town_square_v1_original.blend`](./backup/coastal_town_square_v1_original.blend) (`SHA-256: fc7c829d42965403e77de3300f4ce9cb07d772e920b120b613a33bb072778db6`)
- **Zero runtime Go server or client gameplay logic changes** were made. Only stage assets (`coastal_town_square.blend`, `visual.glb`, `collision.glb`, `traversal.glb`, `stage.json`) and Go test expectations/regression checks were updated.

---

## 1. Visual Previews & Geometry Views

### Town Overview & Districts
- [01_overall_town.png](./pass2-screenshots/01_overall_town.png) · [02_top_down_overview.png](./pass2-screenshots/02_top_down_overview.png)
- [03_civic_center.png](./pass2-screenshots/03_civic_center.png) · [04_residential_quarter.png](./pass2-screenshots/04_residential_quarter.png) · [05_commercial_district.png](./pass2-screenshots/05_commercial_district.png) · [06_harbor_district.png](./pass2-screenshots/06_harbor_district.png) · [07_perimeter_east_gate.png](./pass2-screenshots/07_perimeter_east_gate.png)

### Exact Freelands Isometric Gameplay Views (`viewSpan = 44 m`, `34.54°` pitch)
- [08_gameplay_iso_plaza.png](./pass2-screenshots/08_gameplay_iso_plaza.png) · [09_gameplay_iso_market_harbor.png](./pass2-screenshots/09_gameplay_iso_market_harbor.png)

### Independent Collision & Traversal Geometry
- [10_collision_view.png](./pass2-screenshots/10_collision_view.png) · [11_traversal_view.png](./pass2-screenshots/11_traversal_view.png)

### Close-Up Verification (Polish Pass)
- [14_e3_ramp_closeup.png](./pass2-screenshots/14_e3_ramp_closeup.png) · [14_e6_ramp_closeup.png](./pass2-screenshots/14_e6_ramp_closeup.png) · [14_wall_n0_tower.png](./pass2-screenshots/14_wall_n0_tower.png) · [14_harbor_e11_closeup.png](./pass2-screenshots/14_harbor_e11_closeup.png)

### Live Game Client Evidence (Headless Chromium WebGL)
- [12_live_client_spawn.png](./pass2-screenshots/12_live_client_spawn.png) — Spawned at Tier 2 Civic Plaza (`tick 1334`), showing Market Square & stalls opening east.
- [13_live_client_moved.png](./pass2-screenshots/13_live_client_moved.png) — Player clicked onto `P1` Lower Town / East Forest Highway and descended **`Central Stairs`** (`T2 +3m → T1 0m`) past `Town Guard` onto the open cobblestone highway (`tick 1533`).

---

## 2. Export & Performance Statistics

| Artifact | Pass 1 (Before) | Pass 2 (Expanded Town) | Notes |
|---|---:|---:|---|
| `visual.glb` | `6,053,412 B` (5.77 MB) | **`5,853,788 B` (5.58 MB)** | Organic coastal headland mesh (`5,778` tris) + 18 boulders + watchtower + clean quay |
| `collision.glb` | `649,796 B` (399 objs) | **`543,236 B` (262 objs)** | `203` OBB boxes, `59` cylinders (16 stair handrails + `COL_Exp_Wall_N0_Tower`, 6 removed) |
| `traversal.glb` | `199,912 B` (`~3,000` tris) | **`39,784 B` (`558` tris)** | `16` clean single-component surfaces, `21` exact `1 mm` seams |
| `coastal_town_square.blend` | `2.8 MB` | **`2.67 MB`** | Clean `Stage/Visual/01..12` + `Collision` + `Traversal` + `Gameplay Markers` |
| Packed texture count | `17` (`256×256`) | **`16` (`256×256`)** | Zero new heavy textures added |
| `NavGrid` build time (Go) | `~75 ms` (debug) / `~700 ms` (`-race`) | **`700 ms` (`-race` w/ catalog)** | `76,374` walkable cells across `16` surfaces, **`640` directed seam links** |
| Playable bounds (`traversal.glb` Y-up) | `X:[-51.3, 86.4] Z:[-75.6, 47.9]` | **`X:[-48.0, 128.0] Z:[-88.0, 96.0]`** | `176 m × 184 m`, tiers at `-0.4 / 0.0 / +3.0 / +6.0 m` |

### Walkable `NavGrid` Cells per Surface (`0.5 m` cell size)

| Surface | Cells | Surface | Cells |
|---|---:|---|---:|
| `TRV_Tier1_Ground` | `25,046` | `TRV_E6_East_Ramp` | `358` |
| `TRV_Harbor_Quay_And_Pier` | `17,051` | `TRV_E5_Market_Stairs` | `218` |
| `TRV_Tier3_HighTerrace` | `16,318` | `TRV_E8_East_Ridge_Stairs` | `212` |
| `TRV_NW_Terrace_Ledge` | `5,327` | `TRV_E7_Westcliff_Stairs` | `180` |
| `TRV_Tier2_Plaza` | `4,485` | `TRV_E9_Harbor_Boulevard_Steps` | `132` |
| `TRV_Tier2_EastTerrace` | `4,089` | `TRV_Grand_Stairs` | `115` |
| `TRV_West_Wagon_Ramp` | `426` | `TRV_Central_Stairs` | `97` |
| `TRV_E10_Harbor_East_Steps` | `84` | `TRV_E11_InnerHarbor_Steps` | `84` |

---

## 3. New Modular Assets & Bespoke Landmarks

Reused all existing `Mat_*` materials and packed textures (with `"Col"` corner white vertex color attributes matching existing shader graphs):
- **New `_Lib_Shared` (15):** `cottage_coastal_c` (low `4.6 m` single-story for `Westcliff House 2` so courtyard stays unoccluded), `house_townhouse_tall`, `house_workshop_timber`, `shop_merchant_row`, `warehouse_stone_timber`, `warehouse_commercial_slim`, `fish_market_arcade`, `boatyard_shed`, `watchtower_stone_tall`, `boat_fishing_skiff`, `prop_cargo_crane`, `prop_net_rack`, `prop_well_small`, `prop_firewood_stack`, `prop_garden_bed`.
- **New `_Lib_Stage_Unique` (4):** `Market_Guild_Hall`, `Harbormaster_Hall`, `Harbor_Lighthouse`, `East_Forest_Gate_Wide` (`9.0 m` open arch).

---

## 4. Preserved & Modified Gameplay Landmarks

| Landmark / Entity | Status | Change |
|---|---|---|
| Stage ID (`...1112`), Slug, Name | **Preserved** | Unchanged |
| `The Inn` & `Inn Door` | **Preserved** | Untouched at `(-19.17, 3.0, -13.23)` |
| `The Outfitter` & `Outfitter Door` | **Preserved** | Untouched at `(14.58, 3.0, -11.07)` |
| `Hall of Contemplation` & `Door` | **Preserved** | Untouched at `(8.8, 6.0, -34.5)` |
| `Apothecary`, `Blacksmith`, `Stables` | **Preserved** | Untouched |
| `Central Well`, `Hero Oak`, `Waystone`, `Notice Board` | **Preserved** | Untouched |
| `Harbor_Gatehouse`, `Cottage_T1_Mid`, `Cottage_T1_RampBend`, `Cottage_T2_NW` | **Preserved** | Untouched |
| `Town Guard` & `Town Informant` | **Preserved** | Untouched |
| Spawns `default`, `inn_entrance`, `outfitter_entrance`, `contemplation_hall_entrance` | **Preserved** | Untouched |
| `Town Skirt's Forest Entrance` (`...0005`) | **Relocated (approved Pass 1)** | `(44.145, 0, 3.375)` → **`(89.0, 0, 18.0)`** (`9 m` arch) |
| Spawn `north_gate` | **Relocated (approved Pass 1)** | `(40.5, 0, 4.1)` → **`(83.0, 0, 18.0)`** |
| `VIS_Inst_Cottage_T1_SE` | **Removed (approved Pass 1)** | Cleared `P1` Lower Town / East Forest Highway |
| `VIS_Inst_Market_Stall_1..4` | **Relocated (approved Pass 1)** | Moved into Market Square north recessed bays |
| `VIS_Inst_Sailboat_Harbor_1 & 2` | **Relocated (approved Pass 1)** | Moored beside new Central Merchant Wharf & East Fishing Pier |

---

## 5. Honest Validation Status Breakdown

### Implemented and Validated
- **All 5 districts constructed & visually inspected** in Blender EEVEE screenshots (`01..11`) and live Three.js WebGL (`12..13`).
- **`go test -race ./...` passed 100%** across all server packages (`internal/game/stage` in `17.157s`):
  - `TestCoastalStage_S1..S5`: explicit expanded bounds, `262` colliders, `16` traversal surfaces / `21` exact `1 mm` seams, elevation-aware interaction guard, wire metadata.
  - `TestCollisionWorldCoastalTownSquare`: verifies `203` boxes / `59` cylinders; **all 8 staircase handrail/cheek-wall pairs (`E1`, `E2`, `E5`, `E7`, `E8`, `E9`, `E10`, `E11`) block sideways passage** while centerlines stay clear; **`COL_Exp_Wall_N0_Tower` blocks escaping around the south end of `VIS_Exp_Wall_N_0`**; removed `Boatbuilder`, `GearShed`, and `FishMarket` footprints are clear.
  - `TestTraversalWorldCoastalTownSquare`: exact `1 mm` seams on every `E1–E11` transition + `NW_Terrace_Ledge ↔ Tier3_HighTerrace` strictly disconnected; all `5` spawns & `9` entities resolve within `1 mm` vertically.
  - `TestNavGridCoastalTownSquare`: Civic Plaza reaches **`Market Square`**, **`East Forest Gate`**, **`Exterior East Forest Road` (`X = 115`)**, **`Harbor Square`**, **`Central Merchant Wharf` tip**, **`East Fishing Pier` tip**, **`Westcliff Well Courtyard`**, **`East Residential Terrace`**, **`Hillside Orchard Green`**, and the **cleared `Boatbuilder`, `GearShed`, and `FishMarket` footprints** with **zero collider clips**; all `4` west-shore escape targets and deep ocean `(-60, 85)` return `ErrCannotMove`; **`TRV_West_Wagon_Ramp`** climb succeeds with zero clips.
- **Live isolated single-player E2E playtest** (headless Chromium against ephemeral `:4399` in-memory Go server + `:5199` Vite client, both stopped cleanly):
  - `GET /api/stages/coastal_town_square/visual.glb` returned **`200 OK`**, `Content-Type: model/gltf-binary`, `Content-Length: 5444372`, `Access-Control-Allow-Origin: http://localhost:5199`.
  - Zero page errors, zero failed API/GLB requests (only pre-existing `/favicon.ico` 404 console error).
  - Player spawned on Tier 2 Civic Plaza (`tick 1334`), clicked `P1` highway, descended `Central Stairs` past `Town Guard` onto `P1` (`tick 1533`).

### Implemented but Not Runtime-Tested
- **Simultaneous multiplayer crowd test** (only single-player client tested in this pass).
- **Interactive client clicking of the relocated `East Forest Gate` portal** transition into `town_skirt_forest` (covered by server catalog/transform checks, not clicked in headless script).
- **Visual walkthrough of every individual residential interior alley** inside Three.js client (covered by Blender EEVEE views and Go `NavGrid` tests).

### Not Implemented (Explicitly Out of Scope for Pass 2)
- New NPCs, dialogue, merchants, quests, or archetypes for the new Market Guild Hall, Harbormaster Hall, Fish Market, Boatyard, or Residential Quarter.
- Interior stages for new buildings.
- Go server gameplay logic or client rendering feature changes.

### Pass 2 Polish & Bug-Fix Pass (Completed)
1. **Organic coastal terrain:** Replaced 11 blocky rectangular bluff/slab objects in `07_Expanded_Terrain_Roads` with `VIS_Exp_Organic_Coastal_Terrain` (`3,213` verts / `5,778` tris, `Mat_Grass_Stylized` on plateaus + `Mat_Cliff_Rock` on steep coastal slopes), flat interior tier pads (`VIS_Exp_Tier2_Westcliff_Pad`, `VIS_Exp_Tier2_EastTerrace_Pad`, `VIS_Exp_Tier3_NorthHillside_Pad`), `18` shoreline boulders (`prop_rock_a/b`), and chamfered octagon borders on `Market Square`, `Harbor Square`, and `Westcliff Courtyard`. Re-seated exterior forest trees onto terrain height and removed 9 trees over water, adding 3 dry-land road trees.
2. **Staircase handrail collision:** Added 16 airtight `boundary_railing` box colliders (`COL_Stair_Handrail_<ID>_L/R`) across all 8 staircases (`E1`, `E2`, `E5`, `E7`, `E8`, `E9`, `E10`, `E11`) spanning `[z0-0.3, z1+1.1]` while preserving full `TRV_` tread width.
3. **Removed unwanted structures:** Deleted `VIS_Exp_HAR_Boatbuilder`, `VIS_Exp_HAR_GearShed` (+ `VIS_Exp_NetRack_1/2`), `VIS_Exp_COM_FishMarket`, their 6 colliders, and orphaned dirt road `VIS_Exp_Road_S5`.
4. **Ramp bleed-through fixed:** Carved the `E6` ramp corridor (`X∈[74.6, 82.4], Y∈[11.6, 27.4]`) completely out of `VIS_Exp_Tier2_EastTerrace_Pad` and `VIS_Exp_Organic_Coastal_Terrain`, added `VIS_Exp_Tier1_E6_EastPocket` to seal the east parapet edge, and recessed `VIS_Exp_Organic_Coastal_Terrain` underneath `E3` (`TRV_West_Wagon_Ramp`).
5. **Harbor quay & `E11` alignment:** Removed the old crooked `VIS_Harbor_Stone_Quay_And_Pier` protruding through `E11` and the Harbor Apron, relocated orphaned pier/quay barrels, crates, and lanterns flanking the approach (and updated `PT_Pier_Lantern`), and laid `VIS_Exp_Road_HarborGate_Approach` connecting `Harbor_Gatehouse` straight to `E11`.
6. **West wall south terminus closed:** Instanced `watchtower_stone_tall` as `VIS_Exp_Wall_N0_Tower` at `(-47.9, 32.8, 3.0)` with solid cut-stone cliff foundation (`VIS_Exp_Wall_N0_Tower_Foundation`, to `Z = -1.8 m`) and collider `COL_Exp_Wall_N0_Tower`.

### Known Limitations & Deferred Polish
- `East_Forest_Gate_Wide` uses a solid arch bridge spanning `9 m`; check exact `authored-stage.svelte.spec.ts` node count expectations if re-run.
- **Unresolved Pass 1 items remain unchanged:** `MKR_Landmark_PlazaWell` vs fountain archetype and `MKR_Landmark_HarborGate` destination stage.
- Live headless Chromium playtest (`12..13`) was captured prior to this polish pass; restart your running dev Go server (`:4321`) and hard-refresh your browser (`Cache-Control: max-age=3600`) to load the updated `visual.glb`, `collision.glb`, and `traversal.glb`.
