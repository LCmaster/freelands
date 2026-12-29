# Coastal Town Expansion — Pass 1: Spatial Validation Report

Quantitative validation of [`expansion_layout_spec.json`](file:///home/luizv/.gemini/antigravity/brain/25456e7a-8b0d-45b3-bc10-314a9f031506/scratch/expansion_layout_spec.json) via automated OBB (Separating Axis Theorem) overlap checks, clear-width measurements, isometric occlusion projection (`34.54°` pitch, SSW → NNE), and travel-time estimation (`4.5 m/s`).

Companion proposal: [`urban-layout-proposal.md`](./urban-layout-proposal.md) · Masterplan: [`top-down-layout.png`](./top-down-layout.png)

---

## 1. Town Dimensions & Building Inventory

- **Walled Town Footprint (Blender XY):** `144.0 m` (E–W) × `186.0 m` (N–S) = **`26,784 m²`** (`X ∈ [-52, +92]`, `Y ∈ [-96, +90]`)
- **Outer Natural Terrain Context:** `210.0 m × 234.0 m` (`X ∈ [-78, +132]`, `Y ∈ [-118, +116]`)
- **Building Count:** **`10` existing preserved buildings/gates** + **`34` proposed buildings/landmarks** (incl. relocated `East Forest Gate` twin towers & `SE Breakwater Bastion`)
- **Proposed Building-vs-Building Overlaps:** **`0`**
- **Existing Building-vs-Existing Overlaps (SAT on world AABBs):** `1` apparent overlap (`The Outfitter` vs `Apothecary`, `2.1 m`) — artifact of using world-space AABBs for existing `±20° / -28°` rotated buildings; visually verified distinct and clear in [`02_civic_center.png`](./views/02_civic_center.png).
- **Proposed Public Space Conflicts:** **`0`** across all 5 public spaces.

### Proposed Buildings by District

| District | Count | Typical Height | Footprint Range | New Landmarks |
|---|---:|---:|---:|---|
| B1. Residential — Westcliff (`+3 m`) | 4 + 1 tower | `6.4–7.0 m` | `7.5×6.5` to `8.0×6.5 m` | `Westcliff Watchtower` (`11.0 m`) |
| B2. Residential — East Terrace (`+3 m`) | 4 | `6.2–6.8 m` | `7.5×6.2` to `8.5×6.5 m` | — |
| B3. Residential — North Hillside (`+6 m`) | 7 + 1 tower | `6.4–7.0 m` | `8.0×6.2` to `8.5×6.5 m` | `North Hillside Watchtower` (`12.0 m`) |
| C. Commercial Quarter (`0 m`) | 8 | `5.4–7.0 m` | `8.5×7.5` to `13.5×8.0 m` | `Market Guild Hall` (`10.2 m`) |
| D. Harbor District (`-0.4 m`) | 7 | `4.2–6.8 m` | `8.5×9.0` to `12.0×7.5 m` | `Harbormaster's Hall` (`9.8 m`), `Harbor Lighthouse` (`14.5 m`) |
| E. Town Perimeter | 2 | `7.6–8.5 m` | `5.5×16.0` / `6.0×6.0 m` | `East Forest Gate` (`9 m` arch), `SE Breakwater Bastion` |

---

## 2. Road Clear-Width Verification

Measured strictly as clear walkable width between building OBB footprints on the same elevation tier (`±1.5 m`).

| ID | Road | Tier | Nominal | Clear Width | Target | Length | Conflicts | Status |
|---|---|---|---:|---:|---:|---:|---:|---|
| `P1` | Lower Town / East Forest Highway | Primary | `9.40 m` | **`9.40 m`** | `9–12 m` | `91.2 m` | 0 | **PASS** |
| `P1_EXT` | East Forest Exterior Road | Primary | `9.00 m` | **`9.00 m`** | `9–12 m` | `38.0 m` | 0 | **PASS** |
| `P2` | Harbor Trade Boulevard | Primary | `11.00 m` | **`11.00 m`** | `9–12 m` | `38.4 m` | 0 | **PASS** |
| `P3` | Waterfront Promenade | Primary | `10.00 m` | **`10.00 m`** | `9–12 m` | `106.0 m` | 0 | **PASS** |
| `P4` | Civic Plaza East–West Promenade | Primary | `9.50 m` | **`9.20 m`** | `9–12 m` | `18.0 m` | 1 (`Outfitter` eave `0.3 m`) | **PASS (minor eave touch)** |
| `S1` | Westcliff Avenue | Secondary | `7.00 m` | **`7.00 m`** | `6–8 m` | `29.0 m` | 0 | **PASS** |
| `S2` | East Terrace Street | Secondary | `7.50 m` | **`7.50 m`** | `6–8 m` | `51.0 m` | 0 | **PASS** |
| `S3` | Upper Ridge Way | Secondary | `7.00 m` | **`7.00 m`** | `6–8 m` | `90.0 m` | 0 | **PASS** |
| `S4` | Warehouse & Craft Way | Secondary | `7.00 m` | **`7.00 m`** | `6–8 m` | `47.0 m` | 0 | **PASS** |
| `S5` | Harbor Boatyard Lane | Secondary | `7.00 m` | **`7.00 m`** | `6–8 m` | `26.0 m` | 0 | **PASS** |
| `S6` | Market West Connector | Secondary | `6.50 m` | **`6.50 m`** | `6–8 m` | `26.2 m` | 0 | **PASS** |
| `L1` | Westcliff Cliffside Walk | Residential | `4.50 m` | **`4.50 m`** | `4–5 m` | `30.0 m` | 0 | **PASS** |
| `L2` | Inn Back Lane | Residential | `4.50 m` | **`4.50 m`** | `4–5 m` | `20.0 m` | 0 | **PASS** |
| `L3` | Orchard Garden Lane | Residential | `4.50 m` | **`4.50 m`** | `4–5 m` | `21.0 m` | 0 | **PASS** |
| `L4` | East Warehouse Service Lane | Residential | `4.50 m` | **`4.50 m`** | `4–5 m` | `5.2 m` | 0 | **PASS** |

**Result:** **15 / 15** road segments meet their target clear-width band; **0** proposed building encroachments.

---

## 3. Public Space Dimensions

| Space | Elev | Dimensions | Area | Conflicts |
|---|---:|---:|---:|---:|
| Civic Plaza (Central Well) | `+3.0 m` | `16 × 14 m` | `224 m²` | 0 |
| Market Square | `0.0 m` | `32 × 22 m` | `704 m²` | 0 |
| Harbor Square | `-0.4 m` | `36 × 22 m` | `792 m²` | 0 |
| Westcliff Well Courtyard | `+3.0 m` | `14 × 13 m` | `182 m²` | 0 |
| Hillside Orchard Green | `+6.0 m` | `20 × 14 m` | `280 m²` | 0 |
| **Total dedicated open square area** | — | — | **`2,182 m²`** | **0** |

---

## 4. District Connectivity, Alternate Routes & Travel Times

Every district has **at least 2 independent walkable routes** to the Civic Center and Harbor District:
- **Civic ↔ Harbor:** (1) `E1` Central Stairs → `P1` → `E9` / `P2` Boulevard; (2) `E1` → `Harbor Gatehouse` → `E4`/`E11`; (3) `E3` West Wagon Ramp → `P1` → `P2`.
- **Civic ↔ Commercial / Market Square:** (1) `E1` → `P1` → `S6`; (2) `T2` East → `S2` → `E5` Stairs; (3) `T2` → `E2` → `S3` → `E8` → `E6` Ramp.
- **Civic ↔ Residential (All 3 Pockets):** Westcliff via `NW Terrace Ledge` / `S1` & `L2`; East Terrace via `E5`/`E6`/`S2`; North Hillside via `E2` Grand Stairs, `E7` Westcliff Stairs, and `E8` East Ridge Stairs.

### Estimated Walking Travel Times (at `4.5 m/s` player speed)

| Route | Est. Walk Distance | Travel Time |
|---|---:|---:|
| Civic Plaza → Hall of Contemplation | `27.6 m` | **`6.1 s`** |
| Civic Plaza → Westcliff Courtyard | `70.9 m` | **`15.8 s`** |
| Civic Plaza → Harbor Square | `74.1 m` | **`16.5 s`** |
| Civic Plaza → Market Square | `78.5 m` | **`17.4 s`** |
| Civic Plaza → Orchard Green | `104.9 m` | **`23.3 s`** |
| Civic Plaza → East Forest Gate | `119.6 m` | **`26.6 s`** |
| Market Square → East Forest Gate | `45.4 m` | **`10.1 s`** |
| Market Square → Harbor Square | `93.8 m` | **`20.8 s`** |
| Harbor Square → East Fishing Pier Tip | `67.1 m` | **`14.9 s`** |
| East Forest Gate → Harbor Square | `109.3 m` | **`24.3 s`** |

---

## 5. Bottlenecks & Isometric Camera Visibility Audit

### Potential Bottlenecks Identified
1. **Historic `Harbor_Gatehouse` archway (~`4.4 m` clear):** Narrower than a primary road, by design because it is preserved as a historic inner sea arch. **Mitigation:** Primary maritime traffic uses the **`11.0 m` `P2` Harbor Trade Boulevard** bypass directly east.
2. **Existing `Central Stairs` (`E1`, `5.4 m`) & `West Wagon Ramp` (`E3`, `4.6 m`):** Slightly narrower than `S`-class roads because they are preserved existing masonry geometry. **Mitigation:** Adding `E5` (`7 m` stairs) and `E6` (`7 m` east wagon ramp) removes the single-chokepoint load from `E1`/`E3`.
3. **Existing `Cottage_T2_NW` ↔ `The Inn` gap (`~0.85 m`):** Too narrow for players to walk through cleanly. **Mitigation:** `L2` Inn Back Lane routes around the **west** side of `Cottage_T2_NW`, and Pass 2 collision should seal or keep that tiny gap blocked.

### Isometric Visibility / Occlusion Check (`34.54°` pitch, SSW → NNE)
Projection vector in Blender XY: `(+0.913 H, +1.130 H)` per meter of building height above the target surface.

- **Flagged Occlusion (`1`):** `Westcliff House 2` (`6.8 m` tall, south of `Westcliff Well Courtyard`) projects a soft roof silhouette of **`~10.3 × 3.6 m`** across the **southern rim** of `Westcliff Well Courtyard`.
  - **Impact:** Minor — northern ~70% of the courtyard and the neighborhood well remain clearly visible.
  - **Pass 2 Recommendation:** Keep `Westcliff House 2` single-story (`<= 4.8 m` ridge height) or shift it `2.5 m` south/west so the entire courtyard stays unobstructed.
- **No occlusion flagged** on `Civic Plaza`, `Market Square`, `Harbor Square`, or `Hillside Orchard Green`.

---

## 6. Elevation Connectivity Matrix (`E1–E11`)

Every tier change is strictly explicit (`1 mm` shared-vertex seam in `traversal.glb`). No horizontal proximity implies connectivity.

- `T0 (-0.4 m)` ↔ `T1 (0.0 m)`: **`E4`** (West Quay, `7.8 m`), **`E9`** (Harbor–Boulevard, `11.0 m`), **`E10`** (Harbor East, `7.0 m`), **`E11`** (Inner Harbor Arch, `7.0 m`).
- `T1 (0.0 m)` ↔ `T2 (+3.0 m)`: **`E1`** (Central Stairs, `5.4 m`), **`E3`** (West Wagon Ramp, `4.6 m`), **`E5`** (Market–East Terrace, `7.0 m`), **`E6`** (East Forest Terrace Ramp, `7.0 m`).
- `T2 (+3.0 m)` ↔ `T3 (+6.0 m)`: **`E2`** (Grand Stairs, `6.5 m`), **`E7`** (Westcliff Upper Stairs, `6.0 m`), **`E8`** (East Ridge Stairs, `7.0 m`).
- **Disconnected Proximate Edges (Must Stay Blocked):** Westcliff cliff rim ↔ Boatyard (`+3 m` ↔ `-0.4 m`), `NW Terrace Ledge` ↔ `Tier 3` (`+3 m` ↔ `+6 m`), East Terrace south bluff ↔ `Market Square` (`+3 m` ↔ `0 m`, outside `E5`/`E6`), and underbody of `E3`/`E6` ramps.

---

## 7. Design Targets That Cannot Be Strictly Satisfied (Honest Exceptions)

1. **`P4` Civic Plaza Promenade (`9.2 m` vs. `9–12 m` target with `0.3 m` eave touch):** Preserving `The Outfitter` in place leaves its overhanging corner eave touching the east `0.3 m` edge of the `P4` bounding rectangle. Actual ground clearance between doors/walls remains **`9.2 m`** — well within the comfortable multiplayer target.
2. **Existing `E1` Central Stairs (`5.4 m`) & `E3` West Wagon Ramp (`4.6 m`):** Preserved historic Civic core geometry rather than rebuilt wider. Adding `E5` (`7 m`) and `E6` (`7 m`) distributes heavy multiplayer flow across four Tier 1 ↔ Tier 2 transitions.
3. **`Harbor_Gatehouse` Arch (`~4.4 m`):** Preserved monumentally as an inner sea arch; bypassed by `P2` (`11 m`).
4. **Terrain Flatten / Tree Relocation Required in Pass 2:** As seen in the planning preview, existing `VIS_Terrain_3Tier_Hillside` east slope, `VIS_Terrain_Ground_Heightfield`, `VIS_Inst_Tree_*` scatter, and `VIS_Inst_Cottage_T1_SE` occupy the proposed `Market Square` and `P1` highway footprints and **must be reshaped/relocated in Pass 2** (original `.blend` remains untouched in Pass 1).
5. **Single-Source Visual GLB Size Considerations:** Adding `34` proposed structures will expand `visual.glb` beyond its current `6.0 MB`; Pass 2 should rely strictly on modular `_Lib_Shared` linked duplicates so Three.js GPU memory stays browser-friendly.

---

## 8. Existing Gameplay Entity Conflicts

| Entity | Conflict? | Notes |
|---|---|---|
| `Default Spawn`, `Town Informant` | **None** | Remain on open Tier 2 Civic Plaza. |
| `Town Guard` | **None** | Sits at `(-4.8, -19.0, 0)` just east of `Harbor_Gatehouse` apron, clear of `P1`. |
| `The Inn` & `Inn Door` | **None** | Preserved untouched with cellar hatch. |
| `The Outfitter` & `Outfitter Door` | **None** | Preserved untouched (`0.3 m` eave note on `P4`). |
| `Hall of Contemplation` & `Door` | **None** | Preserved untouched on Tier 3 (`S3` wraps cleanly behind it). |
| `Forest Entrance` portal (`...0005`) | **Relocation needed in Pass 2** | Moves from `(44.15, -3.38, 0)` to **`(89.0, -18.0, 0)`** (`stage.json` update deferred to Pass 2+). |
| `MKR_Landmark_PlazaWell` / `HarborGate` | **None** | Remain unmapped landmarks pending future archetype decisions. |
