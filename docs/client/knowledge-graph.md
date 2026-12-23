# Client Knowledge Graph Interface

**Status:** Client-side prototype using local mock data (no server integration yet; pending `Defense` → `Unarmed` code/data migration)  
**Scope:** SvelteKit/TypeScript UI for exploring the Freelands Knowledge Atlas  
**Related:** [Game Design Document §5](../GDD.md#5-character-progression)

---

## 1. Architecture & Module Layout

All knowledge-graph code is isolated under `client/src/lib/knowledge/` and `client/src/lib/components/knowledge/` with zero new runtime dependencies:

| Layer | File | Responsibility |
|---|---|---|
| **View models** | [`types.ts`](../../client/src/lib/knowledge/types.ts) | Client-side TypeScript types for disciplines, nodes, connections, techniques, character state, and evaluated previews. Not a final wire protocol. |
| **Radial layout engine** | [`radial-layout.ts`](../../client/src/lib/knowledge/radial-layout.ts) | Input-order-independent 9-sector radial discipline wheel algorithm (40° closed ring, monotonic radius derived from exact proficiency requirement, 5 stratum boundary rings, adjacent seam placement, orbital cross-discipline Bézier arcs, sector focus bounds). |
| **Evaluation & formatting** | [`evaluation.ts`](../../client/src/lib/knowledge/evaluation.ts) | Pure functions (no Svelte/DOM imports) for integer-tenths proficiency formatting (`0–999` internal → `0.0–99.9` client display), Stratum derivation, global capacity calculation, node requirement evaluation, independent technique checks, neighbor lookups, and graph bounds. |
| **Dataset** | [`mock-data.ts`](../../client/src/lib/knowledge/mock-data.ts) | Local 117-node mock dataset (81 pure + 36 seam, non-uniform 0–999 integers, passive `(P)` flags) paired with simulated discovery state (`isMockData: true`). **Note:** still uses the removed `Defense` discipline and legacy seams pending the `Defense` → `Unarmed` migration. |
| **Interaction controller** | [`controller.svelte.ts`](../../client/src/lib/knowledge/controller.svelte.ts) | Svelte 5 rune state managing selected/hovered node, discipline sector focus/highlight filter, pan/zoom/fit/sector viewport transforms, and local simulated discovery actions. |
| **UI components** | [`client/src/lib/components/knowledge/`](../../client/src/lib/components/knowledge/) | `KnowledgeAtlasModal.svelte`, `DisciplineLedgerBar.svelte`, `KnowledgeGraphCanvas.svelte`, `NodeInspectPanel.svelte`, and `DisciplineSigilSvg.svelte`. |
| **Tests** | [`evaluation.spec.ts`](../../client/src/lib/knowledge/evaluation.spec.ts), [`radial-layout.spec.ts`](../../client/src/lib/knowledge/radial-layout.spec.ts) | Vitest suites verifying proficiency formatting, Stratum boundaries, requirement checks, node states, shared techniques, canonical 9-discipline `leftId`/`rightId` ring closure, triads, seams, opposing-pole non-adjacency, depth rings, sibling spreading, determinism, and cross-sector SVG paths. |

## 2. Graph Rendering & Interaction Approach

The atlas renders as a single interactive `<svg>` **Radial Knowledge Wheel** inside `KnowledgeGraphCanvas.svelte`, reusing Freelands' handcrafted material palette (`.fl-frame-iron-brass`, `.fl-wood`, `.fl-iron`, `.fl-parchment`, `.fl-gold-text`, `Cinzel` + `Inter`):

- **Radial wheel hierarchy:** (1) Central Freelands astrolabe hub medallion displaying highest Stratum & global capacity, (2) nine upright forged-iron/brass discipline plaques distributed evenly every `40°` along a continuous closed ring (authoritative M4 ring: `Heavy Arms → Blades → Stealth → Marksmanship → Wildcraft → Artifice → Arcana → Restoration → Unarmed → Heavy Arms`), (3) nine adjacent seam markers, (4) knowledge nodes extending radially outward by requirement/stratum (with adjacent 2-discipline convergent nodes anchored directly along their shared seam), and (5) intra-sector radial curves + cross-discipline arcs.
- **Data-driven deterministic placement:** `radial-layout.ts` walks `rightId` links around the closed ring; progression distance (radius) is determined exclusively by each node's individual proficiency requirement (`MIN_NODE_RADIUS + req * 3.25`, expanding uniformly across the entire wheel only when multiple nodes share the same requirement in a sector or seam), independent of input node ordering. Nodes sharing a requirement are always arranged **side by side** laterally on the exact same ring — never staggered radially — inside 5 engraved stratum boundary rings (`0.0`, `20.0`, `40.0`, `60.0`, `80.0`).
- **Internal vs. client representation:** All stored values, comparisons, and radial calculations use server-side integer tenths (`0–999`). Every client-facing label, tooltip, ring marker, and inspection row converts those values for display via `formatProficiency` (`0.0–99.9`, e.g., `250` → `25.0`, `850` → `85.0`, `999` → `99.9`), alongside passive `(P)` badges where classified.
- **Pan, zoom, and sector navigation:** Pointer drag pans smoothly; mouse wheel zooms toward the pointer (`preventDefault` + `stopPropagation` prevent leaking into Threlte `OrbitControls`). Opening the atlas uses a readable zoom (`initViewport`) rather than shrinking illegible labels. Clicking a discipline plaque (on the wheel or in `DisciplineLedgerBar`) highlights its sector wedge and frames it comfortably; clicking the Central Hub clears the sector filter and fits the entire wheel (`Fit Wheel`).
- **Connections:** Intra-sector edges follow radial cubic Béziers (`solid brass` when met, `dashed slate` when unmet). Cross-discipline edges curve along an orbital arc outside the inner discipline ring with subtle dotted styling at rest and a bright golden highlight when either endpoint or a connected sector is selected. Per M4 design, connections represent knowledge relationships and are not necessarily prerequisites. Opposing poles never receive artificial ring connections.
- **Non-color state cues:**
  - *Locked:* dashed slate border + padlock seal.
  - *Available:* double brass border + soft warm drop-shadow + spark seal.
  - *Discovered:* solid gold/bronze border + corner rivets + checkmark seal.
  - *Hybrid / seam nodes (multiple disciplines):* chamfered octagonal frame instead of the single-discipline beveled cartouche.
- **Selection & filtering:** Clicking a node (or pressing `Enter`/`Space` while focused) highlights it and its direct incoming/outgoing neighbors. Clicking any discipline plaque in `DisciplineLedgerBar.svelte` toggles a discipline highlight filter across nodes and edges.

## 3. Canonical Disciplines & Graph Structure

> [!IMPORTANT]
> **Prototype drift notice:** The current client mock dataset (`client/src/lib/knowledge/mock-data.ts`) and its layout tests still contain the removed **`Defense`** discipline and its old seams (`Heavy Arms + Defense`, `Defense + Blades`, `Restoration + Heavy Arms`) because code/data migration is out of scope for this documentation update. The authoritative M4 topology below is the target design.

- **Nine canonical disciplines (closed ring, clockwise):** **Heavy Arms → Blades → Stealth → Marksmanship → Wildcraft → Artifice → Arcana → Restoration → Unarmed → Heavy Arms** (`Defense` has been removed and replaced by `Unarmed`).
- **Nine authoritative adjacent seams (descriptive identities, not classes):**

| Adjacent disciplines | Seam identity | Graph status |
|---|---|---|
| Heavy Arms + Blades | Knight / Vanguard | Pending redesign |
| Blades + Stealth | Assassin / Rogue | Existing structure |
| Stealth + Marksmanship | Sniper / Stalker | Existing structure |
| Marksmanship + Wildcraft | Ranger / Hunter | Existing structure |
| Wildcraft + Artifice | Trapper / Alchemist | Existing structure |
| Artifice + Arcana | Spellwright / Enchanter | Existing structure |
| Arcana + Restoration | Sage / Mystic | Existing structure |
| Restoration + Unarmed | Ascetic / Monk | Pending redesign |
| Unarmed + Heavy Arms | Brawler / Grappler | Pending redesign |

- **117-node graph structure:**
  - **81 pure-discipline nodes** (`9` per discipline): `3` Novice, `2` Apprentice, `2` Adept, `1` Veteran, `1` Elite.
  - **36 adjacent-seam nodes** (`4` per seam): `2` Apprentice, `1` Adept, `1` Elite.
  - **Pending design:** The `9` pure **Unarmed** nodes and the `12` nodes across the three affected seams (`Heavy Arms + Blades`, `Restoration + Unarmed`, `Unarmed + Heavy Arms`) are not yet finalized.
- **Proficiency scale:** Stored `uint16` integers (`0–999`), displayed as `0.0–99.9`. Derived Strata (`Novice`, `Apprentice`, `Adept`, `Veteran`, `Elite`) map the highest Stratum reached to global specialization capacity (`30`, `55`, `75`, `90`, `100`).
- **Graph semantics:** Connections represent knowledge relationships (not necessarily prerequisites), seam discovery requires practice in both adjacent disciplines, discovered knowledge remains permanently discovered, multiple nodes may unlock the same technique, and node/technique requirements are independently validated.
- **Current prototype state:** Demonstrates the interactive 117-node radial layout, side-by-side proficiency alignment, independent technique checks, and local simulated discovery across the legacy dataset (still using `Defense` until migration lands).

## 4. Requirement Evaluation Rules

- **Node discovery state:** `discovered` if present in `discoveredNodeIds`; else `available` iff every `disciplineRequirement` and every required prerequisite is satisfied; else `locked` with explicit missing tenths and missing prerequisite nodes.
- **Technique evaluation:** Computed independently from the unlocking node's checks. Discovering a node never auto-discovers a technique, and discovering a technique never equips it.

## 5. Play Client Integration

- `WorldController` ([`world-state.svelte.ts`](../../client/src/lib/game/world-state.svelte.ts)) owns `knowledgeOpen`, `toggleKnowledge`, `closeKnowledge`, resets it on disconnect/error, closes it first on `Escape`, and toggles it on `K` (ignored when typing in form inputs).
- `PlayHud.svelte` exposes a **Knowledge** button alongside **Inventory**.
- `play/+page.svelte` mounts `KnowledgeAtlasModal` at `z-40` and sets `StageCanvas` `interactive` to `false` while open so world clicks never fire beneath the atlas.

## 6. Simulated Interactions & Non-Implemented Systems

- **Simulated locally (non-persistent):**
  - *Simulate Node Discovery* adds an available node to local in-memory state.
  - *Simulate Technique Discovery (Local)* adds a technique to local in-memory state when unlocked by at least one discovered node and its own proficiency checks pass.
  - *Reset Simulation* restores the initial mock snapshot.
- **Explicitly out of scope:** Server persistence/discovery, proficiency gain mechanics, technique specialization/loadouts (5-slot limit, global capacity spending), Places of Contemplation, technique execution, and combat integration.

## 7. Data Needed From Future Server Integration

When server-side M4 systems are built, replacing `mock-data.ts` and local simulation actions will require the server to provide:

1. Canonical catalogue of the **nine disciplines** (IDs, display names, descriptions, ordering).
2. Knowledge graph **nodes** (IDs, names, descriptions, discipline associations, discipline requirements, prerequisite node IDs, linked technique IDs, and layout coordinates or grouping metadata).
3. Graph **connections** (source/target node IDs and whether each edge is a hard prerequisite).
4. **Technique definitions** (IDs, names, descriptions, discipline associations, independent proficiency requirements, slot kind, global specialization cost, and discipline allocations).
5. Authoritative **character progression state** (stored `0–999` proficiency tenths per discipline, discovered node IDs, discovered technique IDs).
6. Authoritative **discovery actions/responses** validating and persisting node and technique discoveries server-side.
