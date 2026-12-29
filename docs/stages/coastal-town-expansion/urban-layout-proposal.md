# Coastal Town Expansion — Pass 1: Urban Layout Proposal

> **Status:** Pass 1 Proposal — **Awaiting explicit user review and approval before Pass 2 construction.**  
> **Scope:** Spatial layout, district organization, circulation widths, public spaces, elevation connections, and collision/traversal planning only. No source `.blend`, server code, client code, or production `.glb` files were modified.

![Top-Down Masterplan](./top-down-layout.png)

---

## 1. Existing Scene Baseline Audit

Inspected directly from [`data/stages/coastal_town_square/coastal_town_square.blend`](../../../data/stages/coastal_town_square/coastal_town_square.blend) (Blender `5.2.3 LTS`, `METRIC`, `scale_length = 1.0`, SHA-256 `fc7c829d42965403e77de3300f4ce9cb07d772e920b120b613a33bb072778db6`).

- **Coordinate System:** Blender Z-up (`+X` = East / forest, `+Y` = North / uphill, `+Z` = Elevation). Freelands / Three.js Y-up maps as `(x, z, -y)`.
- **Gameplay Camera:** Orthographic isometric camera looking **SSW → NNE** (`offset = (-42, -52, +46)` in Blender / `(-42, +46, +52)` in Freelands), downward pitch **`34.54°`**.
- **Existing Walkable Footprint (`traversal.glb`):** `137.7 m × 123.5 m` (walled core roughly `X ∈ [-48, +46], Y ∈ [-24, +46]` with outer ground skirt to `X = +86.4, Y = +75.6`).
- **Existing Geometry:** `399` static collision objects (`210` boxes, `189` cylinders; includes the West Wagon Ramp underbody & retaining wall seal), `8` single-component traversal meshes with `8` exact `1 mm` shared-vertex seams (`238` directed NavGrid portal links).
- **Existing Elevation Tiers:**
  - `Tier 0 (-0.4 m)`: Stone Quay & West Wooden Pier (`VIS_Harbor_Stone_Quay_And_Pier`).
  - `Tier 1 (0.0 m)`: Lower Ward (`Harbor_Gatehouse`, `Stables`, `Blacksmith`, `Cottage_T1_Mid`, `Cottage_T1_RampBend`, `Cottage_T1_SE`, `East_Forest_Gate`).
  - `Tier 2 (+3.0 m)`: Trade & Tavern Square (`Central Plaza`, `Well`, `Hero Oak`, `Waystone`, `Notice Board`, `The Inn`, `The Outfitter`, `Apothecary`, `Cottage_T2_NW`).
  - `Tier 3 (+6.0 m)`: High Terrace (`Hall of Contemplation`, stone balustrades, grand stairs).
- **Existing Gameplay Markers (`16`):** `5` spawn points (`default` at `(0, 0.5, 3)`, `north_gate`, `inn_entrance`, `outfitter_entrance`, `contemplation_hall_entrance`), `3` building/door pairs (`The Inn`, `The Outfitter`, `Hall of Contemplation`), `Town Guard` `(-4.8, -19.0, 0)`, `Town Informant` `(3.8, 3.2, 3)`, `Forest Entrance` portal, plus unmapped `Plaza Well` and `Harbor Gate`.

---

## 2. Proposed Overall Footprint & Urban Philosophy

| Metric | Existing Core | Proposed Expanded Town |
|---|---|---|
| Walled Town Dimensions (Blender XY) | `~94 m × 70 m` | **`144 m × 186 m`** (`X ∈ [-52, +92], Y ∈ [-96, +90]`) |
| Outer Natural Terrain Skirt | `X ∈ [-58, 102], Y ∈ [-40, 98]` | `X ∈ [-78, 132], Y ∈ [-118, 116]` |
| Major Public Squares | 1 (Civic Plaza) | **3 Major Squares + 2 Courtyards** |
| Preserved Buildings / Gates | 10 + East Gate | **10 preserved in place** + 1 cottage relocated + East Gate moved east |
| Proposed New Buildings / Landmarks | 0 | **34** (incl. relocated East Forest Gate & twin piers) |
| Explicit Elevation Transitions | 4 (`E1–E4`) | **11 (`E1–E11`)** |

**Design Principle:** The existing Town Square becomes the **historic elevated Civic Heart** overlooking a spacious working harbor to the south, a bustling open-air Commercial Quarter and Market Square to the east, and quiet organic Residential terraces wrapping west, east, and north. Tall landmarks sit on the **north/east** rims while low structures (`4.2–6.8 m`) sit on the **south/west** rims so Freelands' `34.5°` SSW→NNE camera reads streets, doors, and player avatars clearly without heavy reliance on roof fading.

![Overall Town Composition](./views/01_overall_town.png)

---

## 3. Five Functional Districts

### A. Civic Center (`T2 +3.0 m` & `T3 +6.0 m`, `X ∈ [-29, +31], Y ∈ [-11, +46]`)
- **Role:** Historic heart, starting spawn, quest/informant hub, and architectural crown.
- **Preserved Intact:** `The Inn` (`(-18.6, 12.5)` + cellar hatch), `The Outfitter` (`(14.3, 10.2)`), `Apothecary` (`(23.2, 7.0)`), `Hall of Contemplation` (`(9.9, 34.1)`), `Central Well`, `Hero Oak`, `Waystone`, `Notice Board`, `Cottage_T1_Mid`, `Cottage_T1_RampBend`, `E1 Central Stairs`, `E2 Grand Stairs`, `E3 West Wagon Ramp`.
- **Multiplayer Clarity:** Main plaza walking ring remains open; NPCs (`Town Informant`, `Town Guard`) sit along edges rather than in primary flow lines.

![Civic Center Isometric View](./views/02_civic_center.png)

### B. Residential Quarter (`T2 +3.0 m` & `T3 +6.0 m`)
Three quieter, organically clustered pockets surrounding the Civic Core with garden gaps between houses:
- **B1. Westcliff (`T2 +3.0 m`, `X ∈ [-46, -9], Y ∈ [+20, +70]`):** Connects directly to the existing `NW Terrace Ledge` and `Cottage_T2_NW`. `4` residential cottages/domestic workshop (`RW1–RW3, RW5`), `Westcliff Well Courtyard` (`14 × 13 m`), `L1 Westcliff Cliffside Walk`, `L2 Inn Back Lane`, and **`Westcliff Watchtower`** (`11 m`) overlooking the bay.
- **B2. East Terrace (`T2 +3.0 m`, `X ∈ [+31, +86], Y ∈ [+22, +48]`):** Elevated overlook directly north of Market Square. `4` cottages/tailor (`RE1–RE4`) strung along `S2 East Terrace Street` (`7.5 m`), linked to Market Square by `E5` stairs and `E6` wagon ramp.
- **B3. North Hillside (`T3 +6.0 m`, `X ∈ [-16, +84], Y ∈ [+48, +88]`):** Wraps behind the Hall of Contemplation along `S3 Upper Ridge Way` (`7 m`). `7` hillside cottages/weaver (`RN1–RN7`), `Hillside Orchard Green` (`20 × 14 m`), `L3 Orchard Garden Lane`, and **`North Hillside Watchtower`** (`12 m`).

![Residential Quarter Isometric View](./views/03_residential_quarter.png)

### C. Commercial Quarter (`T1 0.0 m`, `X ∈ [+12, +88], Y ∈ [-36, +22]`)
- **Role:** Primary trade hub connecting the Civic Center, Harbor District, and East Forest Highway.
- **Preserved Anchors:** `Stables` (`(19.8, -7.3)`) and `Blacksmith` (`(34.0, -1.6)`) sit naturally on the north side of `P1` and west rim of `Market Square`.
- **Market Square (`32 × 22 m`, `704 m²`):** Wide open plaza framed on the north by **`Baker & Provisions`** and the landmark **`Market Guild Hall`** (`10.2 m`, north rim), on the east by **`Chandler & Rope Shop`** and **`Cooper & Cask Workshop`**, and kept wide open to the south/west (`P1` / `S6`) for unobstructed crowds.
- **South Commercial Block & Freight Zone:** **`Fish Market Arcade`** (`5.4 m`, open-sided timber arcade along `P2`), **`Tailor & Clothier`**, **`Warehouse A (Grain & Spice)`**, **`Warehouse B (Timber & Iron)`**, and **`S4 Warehouse & Craft Way`** (`7 m`) with loading access and service lane `L4` (`4.5 m`).

![Commercial District Isometric View](./views/04_commercial_district.png)

### D. Harbor District (`T0 -0.4 m`, `X ∈ [-48, +78], Y ∈ [-96, -36]`)
- **Role:** Expansive working medieval port anchored by **`Harbor Square`** (`36 × 22 m`, `792 m²`) and a continuous **`10 m` Waterfront Promenade (`P3`)**.
- **Historic Transition:** Preserved `Harbor_Gatehouse` (`(-8.1, -24.4)`) serves as a dramatic **Historic Inner Sea Arch** overlooking the harbor; players and cargo bypass its narrow arch smoothly via the **`11 m` `P2 Harbor Trade Boulevard`**.
- **Working Facilities:**
  - **West Boatyard & Dry-Dock:** Open slipway apron, **`Boatbuilder Shed`**, and **`Rigging & Sail Loft`** along `S5 Harbor Boatyard Lane` (`7 m`).
  - **Three Piers:** Preserved `West Pier` + new **`Central Merchant Wharf`** (`9 × 24 m`) + new **`East Fishing Pier`** (`7 × 24 m`). Existing sailboats relocate cleanly to the outer new piers in Pass 2.
  - **East Working Quay:** **`Harbormaster's Hall & Customs`** (`9.8 m`, landmark), **`Fish Processing & Smokehouse`**, **`Net & Tackle Yard`**, **`Harbor Salt Warehouse`**, and **`Harbor Lighthouse / Beacon`** (`14.5 m`) capping the East Breakwater Mole (`X = 69, Y = -68`).

![Harbor District Isometric View](./views/05_harbor_district.png)

### E. Town Perimeter (Mixed `0..+6 m`)
- **Relocated Outer `East Forest Gate`:** Moved from `(44.15, -3.38)` to **`(89.0, -18.0, 0)`** on **`P1`**, featuring twin flanking towers around a generous **`9 m` open archway** leading onto `P1_EXT` (`9 m` packed-dirt forest road to `X = +128`).
- **Expanded Defensive Curtain Wall:** Wraps smoothly from the West Shore bastion north around Westcliff & North Hillside (`Z = +6 m`), drops down the east bluff outside East Terrace & Commercial Quarter, passes the relocated East Forest Gate, and terminates cleanly at **`SE Breakwater Bastion`** (`(76, -48, -0.4)`) and the East Breakwater Mole.
- **Viewpoints:** `Westcliff Watchtower` (`(-42.5, 67.5, +3)`), `North Hillside Watchtower` (`(14.5, 82.0, +6)`), and `Lighthouse Mole` (`(69, -68, -0.4)`).

---

## 4. Road & Circulation Network (Actual Clear Widths)

| ID | Road Name | Category | Target | Measured Clear | Length | Connects |
|---|---|---|---:|---:|---:|---|
| `P1` | Lower Town / East Forest Highway | Primary | 9–12 m | **9.4 m** | 91.2 m | Harbor Gate Plaza ↔ `P2` ↔ Market Sq ↔ East Forest Gate |
| `P1_EXT` | East Forest Exterior Road | Primary | 9–12 m | **9.0 m** | 38.0 m | East Forest Gate ↔ Town Skirt Forest Edge |
| `P2` | Harbor Trade Boulevard | Primary | 9–12 m | **11.0 m** | 38.4 m | `P3` Promenade ↔ Harbor Sq ↔ `E9` ↔ `P1` / Market Sq |
| `P3` | Waterfront Promenade | Primary | 9–12 m | **10.0 m** | 106.0 m | Boatyard ↔ West Pier ↔ Harbor Sq ↔ Central Wharf ↔ East Pier ↔ Lighthouse |
| `P4` | Civic Plaza East–West Promenade | Primary | 9–12 m | **9.2 m** | 18.0 m | Central Stairs ↔ Civic Plaza ↔ Outfitter Approach *(existing Outfitter eave touches 0.3 m)* |
| `S1` | Westcliff Avenue | Secondary | 6–8 m | **7.0 m** | 29.0 m | NW Terrace Ledge ↔ Westcliff Courtyard ↔ `E7` Stairs |
| `S2` | East Terrace Street | Secondary | 6–8 m | **7.5 m** | 51.0 m | Civic T2 East ↔ `E5` Stairs ↔ `E8` Stairs ↔ `E6` Ramp |
| `S3` | Upper Ridge Way | Secondary | 6–8 m | **7.0 m** | 90.0 m | `E7` Stairs ↔ Hall North ↔ `E8` Stairs ↔ Orchard Green |
| `S4` | Warehouse & Craft Way | Secondary | 6–8 m | **7.0 m** | 47.0 m | `P2` Boulevard ↔ Commercial Warehouses ↔ `E10` Steps |
| `S5` | Harbor Boatyard Lane | Secondary | 6–8 m | **7.0 m** | 26.0 m | Harbor Square ↔ Boatyard Slipway ↔ Boatbuilder |
| `S6` | Market West Connector | Secondary | 6–8 m | **6.5 m** | 26.2 m | `P1` Highway ↔ Blacksmith ↔ Market Square |
| `L1` | Westcliff Cliffside Walk | Residential | 4–5 m | **4.5 m** | 30.0 m | Westcliff South ↔ Courtyard ↔ W. Watchtower |
| `L2` | Inn Back Lane | Residential | 4–5 m | **4.5 m** | 20.0 m | West Wagon Ramp Top ↔ NW Terrace ↔ Courtyard |
| `L3` | Orchard Garden Lane | Residential | 4–5 m | **4.5 m** | 21.0 m | `S3` Ridge Way ↔ North Cottages ↔ N. Watchtower |
| `L4` | East Warehouse Service Lane | Residential | 4–5 m | **4.5 m** | 5.2 m | `S4` Warehouse Way ↔ `P1` Highway |

---

## 5. Public Spaces Summary

| ID | Space | District | Elev | Dimensions | Gross Area | Primary Purpose & Unobstructed Area |
|---|---|---|---:|---:|---:|---|
| `PS_Civic_Plaza` | Civic Plaza (Central Well) | Civic | `+3.0 m` | `16 × 14 m` | `224 m²` | Starting spawn, quest hub, hero landmark approaches (well/oak on rims) |
| `PS_Market_Square` | Market Square | Commercial | `0.0 m` | `32 × 22 m` | `704 m²` | Open-air trading & events; recessed stalls leave `~26 × 16 m` open core |
| `PS_Harbor_Square` | Harbor Square | Harbor | `-0.4 m` | `36 × 22 m` | `792 m²` | Maritime arrivals, cargo staging, pier hub (zero internal blockers) |
| `PS_Westcliff_Courtyard` | Westcliff Well Courtyard | Residential | `+3.0 m` | `14 × 13 m` | `182 m²` | Quiet neighborhood well, benches & social green |
| `PS_Orchard_Green` | Hillside Orchard Green | Residential | `+6.0 m` | `20 × 14 m` | `280 m²` | Communal hillside overlook green, low perimeter fruit trees |

---

## 6. Explicit Elevation Transitions (`E1–E11`)

Every tier transition is modeled as an explicit, non-proximity-inferred stair or ramp surface matching Freelands' existing `1 mm` shared-vertex seam architecture:

| ID | Name | Status | Type | Transition | Width | Grade |
|---|---|---|---|---|---:|---|
| `E1` | Central Stairs | Existing | Stairs | `T1 (0m) ↔ T2 (+3m)` | `5.4 m` | `67%` |
| `E2` | Grand Stairs | Existing | Stairs | `T2 (+3m) ↔ T3 (+6m)` | `6.5 m` | `67%` |
| `E3` | West Wagon Ramp | Existing | Ramp | `T1 (0m) ↔ T2 (+3m)` | `4.6 m` | `14%` (curved) |
| `E4` | West Quay Steps | Existing | Steps | `T0 (-0.4m) ↔ T1 (0m)` | `7.8 m` | `12%` |
| `E5` | Market–East Terrace Stairs | Proposed | Stairs | `T1 (0m) ↔ T2 (+3m)` | `7.0 m` | `38%` |
| `E6` | East Forest Terrace Ramp | Proposed | Ramp | `T1 (0m) ↔ T2 (+3m)` | `7.0 m` | `20%` (wagon) |
| `E7` | Westcliff Upper Stairs | Proposed | Stairs | `T2 (+3m) ↔ T3 (+6m)` | `6.0 m` | `38%` |
| `E8` | East Ridge Stairs | Proposed | Stairs | `T2 (+3m) ↔ T3 (+6m)` | `7.0 m` | `38%` |
| `E9` | Harbor–Boulevard Steps | Proposed | Steps | `T0 (-0.4m) ↔ T1 (0m)` | `11.0 m` | `13%` |
| `E10` | Harbor East Quay Steps | Proposed | Steps | `T0 (-0.4m) ↔ T1 (0m)` | `7.0 m` | `13%` |
| `E11` | Inner Harbor Arch Steps | Proposed | Steps | `T0 (-0.4m) ↔ T1 (0m)` | `7.0 m` | `13%` |

![Elevation Transitions Overview](./views/06_elevation_transitions.png)

---

## 7. Justified Relocations of Existing Elements (Pass 2 Planning)

| Asset | Original Position | Proposed Handling | Reason |
|---|---|---|---|
| `VIS_Inst_Cottage_T1_SE` | `(20.9, -20.5, 0)` | Relocate / reuse as Commercial cottage slot | Sits directly inside the path of `P1` Lower Town / East Forest Highway (`Y ∈ [-23.6, -14.2]`). |
| `VIS_Inst_East_Forest_Gate` | `(44.15, -3.38, 0)` | Relocate east to **`(89.0, -18.0, 0)`** (`9 m` arch) | Expands the eastern curtain wall around Market Square & East Terrace, opening a straight `P1` highway. |
| Inner East/North/South Curtain Walls | Old tight ring | Expand outward into new perimeter wall | Removes internal barriers while preserving `Harbor_Gatehouse` & SW sea wall flank intact. |
| `VIS_Inst_Sailboat_Harbor_1 & 2` | West Quay inner apron | Shift south alongside Central Wharf & East Pier | Clears the new `Harbor Square` apron while keeping active moored vessels visible from `P3`. |

*(None of these changes were made to the original source `.blend` file — they are previewed strictly inside [`coastal_town_expansion_plan.blend`](./coastal_town_expansion_plan.blend).)*

---

## 8. Collision & Traversal Architecture Plan (No Redesign Required)

The expanded town fits cleanly into Freelands' existing three-layer pipeline:
- **Visual (`Visual`):** Modular stylized asset instances (`_Lib_Shared`) + expanded bespoke terrain slabs, piers, and landmarks (`_Lib_Stage_Unique`). Note: Pass 2 will split `visual.glb` carefully so total draw calls remain browser-friendly.
- **Collision (`Collision`):** Unit-scale `box` / `cylinder` primitives with `extras["freelands_shape"]` and `extras["freelands_collision_kind"]` enclosing every solid building, retaining wall, ramp underbody (preserving the West Wagon Ramp fix!), curtain wall, tree trunk, and water boundary — leaving **all 3 public squares, 2 courtyards, gate arches, and door approaches** completely clear.
- **Traversal (`Traversal`):** Clean single-component meshes per tier (`TRV_Tier0_Harbor`, `TRV_Tier1_Commercial`, `TRV_Tier2_Westcliff`, `TRV_Tier2_EastTerrace`, `TRV_Tier3_NorthHillside`, plus existing `TRV_Central_Stairs`, `TRV_Grand_Stairs`, `TRV_West_Wagon_Ramp`, `TRV_Tier2_Plaza`, `TRV_Tier3_HighTerrace`) linked strictly via **`1 mm` shared-vertex seams (`E1–E11`)** — zero proximity-inferred jumps and zero walkable surfaces under solid masonry ramps.

---

## 9. Deliverables Index

- **Masterplan:** [`top-down-layout.png`](./top-down-layout.png)
- **Validation Report:** [`spatial-validation-report.md`](./spatial-validation-report.md)
- **Blender Planning Scene:** [`coastal_town_expansion_plan.blend`](./coastal_town_expansion_plan.blend)
- **Isometric Camera Previews:**
  - [`01_overall_town.png`](./views/01_overall_town.png)
  - [`02_civic_center.png`](./views/02_civic_center.png)
  - [`03_residential_quarter.png`](./views/03_residential_quarter.png)
  - [`04_commercial_district.png`](./views/04_commercial_district.png)
  - [`05_harbor_district.png`](./views/05_harbor_district.png)
  - [`06_elevation_transitions.png`](./views/06_elevation_transitions.png)

> **Next Step:** Please review the masterplan, isometric views, and [spatial-validation-report.md](./spatial-validation-report.md). Pass 2 (terrain modeling, building construction, collision/traversal authoring) will not begin until explicitly approved.
