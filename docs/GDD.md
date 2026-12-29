# FREELANDS
## Game Design Document

**Version:** 0.6  
**Status:** Living design document  
**Genre:** 3D Isometric Fantasy MMORPG  
**Platform:** Web Browser  
**Client Technology:** SvelteKit, TypeScript, Three.js  
**Server Technology:** Go  
**Code License:** Apache License 2.0  
**Asset License:** CC0 1.0 (intended direction)

---

# 1. Game Overview

## 1.1 Concept

Freelands is a 3D isometric fantasy MMORPG set on a vast continent filled with ancient civilizations, independent kingdoms, frontier settlements and unexplored territories.

Players arrive from distant lands, bringing their own reasons for seeking a new life in Freelands.

They are not chosen heroes destined to save the world. They are adventurers who can explore, fight, trade, craft, gather resources, build relationships, discover forgotten places and establish themselves in the world.

The game emphasizes freedom of progression, meaningful exploration, player-driven economic activity and a living fantasy world.

## 1.2 Core Identity

Freelands is built around five fundamental ideas:

1. **A world worth inhabiting:** A rich fantasy setting with recognizable places, memorable inhabitants, history and mysteries.
2. **Freedom of identity:** Characters are not restricted to predefined classes. Players develop their own capabilities through their actions and choices.
3. **Meaningful activities:** Combat, exploration, crafting, gathering and trading are all legitimate ways to progress.
4. **A living multiplayer world:** Players share an environment, interact with one another and participate in its economy.
5. **Discovery over exposition:** The world reveals its history and secrets through exploration, characters, places and experiences.

## 1.3 Design Philosophy

Freelands should feel like an adventure rather than a checklist.

Players should be able to spend an evening exploring a forest, learning blacksmithing, trading between settlements, hunting dangerous creatures or helping another player.

There should be no requirement to follow a single main storyline or specialize in combat to enjoy the game.

The world exists independently of any individual player's journey.

---

# 2. Inspirations and Creative Direction

Freelands draws inspiration from several fantasy games, while developing its own identity.

| Inspiration | Design lessons |
|---|---|
| Dofus / Wakfu | Distinctive fantasy identity, mythology, memorable creatures and cultures |
| Tibia | Exploration, mystery, environmental storytelling and interconnected discoveries |
| Ragnarok Online | Memorable locations, social hubs, atmosphere and recognizable creatures |
| Skyrim | Freedom of progression, exploration and player-defined specialization |
| Torchlight II | Colourful adventure, charm and memorable environments |
| Diablo III | Isometric presentation and environmental composition |
| Path of Exile 2 | Material quality, lighting and environmental detail |

These are sources of inspiration, not templates to reproduce.

Freelands should develop original creatures, civilizations, locations, stories, visual identities and gameplay systems.

---

# 3. The World of Freelands

## 3.1 The Continent

Freelands is a vast continent surrounded by islands, archipelagos and distant seas.

It contains several different kinds of territory:

- Established kingdoms and civilizations.
- Independent cities and settlements.
- Small frontier communities.
- Ancient ruins and forgotten civilizations.
- Vast wilderness regions.
- Unmapped or poorly understood territories.
- Islands and archipelagos with their own histories.

The continent is not an empty frontier. Its inhabitants have their own cultures, histories, political relationships and understanding of the world.

Some regions are well established, while others remain difficult to access or poorly explored by outsiders.

## 3.2 Political Landscape

The continent does not belong to a single unified empire.

Its political landscape includes:

- Independent kingdoms.
- City-states.
- Duchies and principalities.
- Independent settlements.
- Unclaimed territories.
- Other forms of political organization that may emerge as the setting develops.

Relations between these powers are politically tense.

Rivalries, territorial disputes, competing interests and occasional wars exist, but most people continue living ordinary lives.

Political conflict should create opportunities for stories and gameplay without making the entire world feel like it is constantly collapsing.

## 3.3 The Outside World

The lands beyond Freelands are deliberately undefined.

People in Freelands know that other lands exist. Ships occasionally arrive from distant places, and foreign merchants, travellers, adventurers and explorers are familiar, particularly in major ports.

However, the wider world beyond the continent is outside the initial scope of the setting.

The player's homeland and the detailed geography, kingdoms and cultures beyond Freelands do not need to be established at the beginning.

This allows future expansion without requiring a complete world map or cosmology upfront.

## 3.4 The Player's Arrival

The player is a newcomer arriving from beyond the continent.

Their reason for coming is personal.

They may seek adventure, opportunity, knowledge, wealth, freedom, a new beginning or simply somewhere to go.

The opening experience introduces the player to Freelands through the arrival itself rather than a lengthy exposition sequence.

The exact starting settlement and opening location remain to be developed.

---

# 4. Character Creation and Origins

## 4.1 Playable Races

The initial playable race is **Human**.

Other races may be introduced later as the world and its civilizations develop.

The initial character system should not require a complete generalized race-management framework.

Character appearance and identity should be independent of gameplay advantages.

Humans initially have no racial bonuses, exclusive attributes, abilities or mechanical advantages.

## 4.2 Character Identity

Each initial character is identified by:

- A unique character ID.
- An account ID identifying its owner.
- A globally unique character name.

Character names must be unique across the game:

- The server enforces name uniqueness during character creation.
- Name comparisons use a normalized representation to prevent case-based duplicates.
- Exact name length limits and allowed character rules will be defined before implementation.
- Persistence must enforce uniqueness at the database level to prevent concurrent duplicate creation races.

## 4.3 Character Creation

Character creation takes place during the opening interaction with a guard.

Rather than creating a character before entering the game, the player arrives in Freelands and is questioned about their business.

The interaction introduces the player to the world while allowing them to define their character.

The player can determine:

- Character name.
- Gender.
- Physical appearance.
- Face.
- Hair.
- Other available visual characteristics.

The guard's dialogue can adapt to the player's selected gender and appearance.

The exact character customization options remain open.

### Attribute allocation

All characters begin with the same baseline attribute allocation rules:

| Rule | Value |
|---|---:|
| Starting value per attribute | 10 |
| Minimum attribute value | 10 |
| Maximum attribute value | 25 |
| Number of attributes | 5 |
| Free points to distribute | 25 |
| Total attribute budget | 75 |
| Point allocation cost | 1:1 |

- Every attribute starts at 10.
- Players distribute 25 additional points during character creation.
- Each additional point costs 1 allocation point (1:1).
- No attribute may be below 10 or above 25.
- The final sum of all five attributes must equal 75.
- Character creation cannot be completed with unspent points.

These are the initial MVP rules and do not include tiered point costs, attribute flaws, or alternative allocation systems.

## 4.4 Character Origins

Origins represent the character's personal reason for arriving in Freelands.

They are narrative introductions and onboarding experiences, not character classes or gameplay builds.

Potential origins include:

- Adventurer.
- Merchant.
- Scholar.
- Craftsman.
- Wanderer.
- Condemned.

These are illustrative possibilities, not a finalized list.

All origins begin at the same physical location.

### Mechanical equality

Every character starts with the same mechanical baseline:

- Same starting equipment.
- Same starting items.
- Same starting money.
- Same starting attribute baseline and allocation budget.
- Same starting discipline proficiencies (all nine disciplines initialized to 0.0) and no pre-discovered knowledge or techniques.
- Same gameplay opportunities.

Origins must not grant exclusive contacts, resources, abilities, knowledge or other mechanical advantages.

### Opening experience

The origin determines how the player answers the guard's question and introduces their first narrative experience.

Different introductions may lead to different tutorial situations or small introductory quests, but all players eventually join the same open world.

---

# 5. Character Progression

## 5.1 Core Progression Philosophy

Freelands has **no character levels**, **no generic character XP**, and **no predefined character classes**.

Players are not assigned to fixed archetypes such as warrior, mage, archer, or blacksmith. Instead, a character's capabilities are shaped by distinct, interacting concepts that must not be conflated:

- **Attributes:** Innate character capabilities (allocated at creation and adjustable via respecialization; see [Section 5.9](#59-relationship-with-character-attributes)).
- **Disciplines:** Areas of learned mastery.
- **Proficiency:** Measures development within a discipline.
- **Knowledge:** What a character has discovered.
- **Techniques:** Specialized capabilities acquired through discovery.
- **Equipment:** Determines available tools and technique compatibility (see [Section 5.8](#58-equipment-and-technique-compatibility)).

The progression loop is:

**Gameplay → Proficiency → Discovery → Specialization → Experimentation → Mastery → Further Discovery**

```mermaid
flowchart LR
    Gameplay["Gameplay"] --> Proficiency["Proficiency"]
    Proficiency --> Discovery["Discovery"]
    Discovery --> Specialization["Specialization"]
    Specialization --> Experimentation["Experimentation"]
    Experimentation --> Mastery["Mastery"]
    Mastery --> FurtherDiscovery["Further Discovery"]
```

Characters develop proficiency by performing meaningful gameplay actions. Proficiency improves their capabilities and provides access to knowledge. Techniques are capabilities that characters discover and specialize in — they are **not** the foundation of discipline progression. A character can advance discipline proficiency without discovering, equipping, or using techniques.

## 5.2 Disciplines and Proficiency

Freelands defines **nine canonical disciplines**. This count is a deliberate game-design decision and is not intended to be casually expanded.

> [!IMPORTANT]
> **Defense has been removed and replaced by Unarmed.** Unarmed is one of the nine canonical disciplines, not an additional tenth discipline. Basic blocking and defensive capabilities do not require investment in a Defense discipline.

The nine canonical disciplines are:

1. **Heavy Arms**
2. **Blades**
3. **Stealth**
4. **Marksmanship**
5. **Wildcraft**
6. **Artifice**
7. **Arcana**
8. **Restoration**
9. **Unarmed**

A **discipline** represents an independent field of learned mastery developed through relevant gameplay activities. Disciplines:

- Progress independently of one another.
- Maintain their own persisted proficiency record for each character.
- Scale mastery benefits directly from proficiency (see [Section 5.3](#53-strata-specialization-capacity-and-discipline-mastery)).
- Provide prerequisites for knowledge discovery and techniques.
- Constrain specialization investments across a character's loadout.
- Remain independent of character attributes, equipment, and character classes.

### The Clockwise Discipline Ring and Adjacent Seams

The nine disciplines form a closed clockwise ring:

**Heavy Arms → Blades → Stealth → Marksmanship → Wildcraft → Artifice → Arcana → Restoration → Unarmed → Heavy Arms**

```mermaid
flowchart LR
    HA["Heavy Arms"] --> BL["Blades"]
    BL --> ST["Stealth"]
    ST --> MK["Marksmanship"]
    MK --> WC["Wildcraft"]
    WC --> AF["Artifice"]
    AF --> AR["Arcana"]
    AR --> RS["Restoration"]
    RS --> UN["Unarmed"]
    UN --> HA
```

Adjacent disciplines form **knowledge seams**. These seam identities are descriptive themes, **not** character classes:

| Adjacent disciplines | Seam identity |
|---|---|
| **Heavy Arms + Blades** | Knight / Vanguard |
| **Blades + Stealth** | Assassin / Rogue |
| **Stealth + Marksmanship** | Sniper / Stalker |
| **Marksmanship + Wildcraft** | Ranger / Hunter |
| **Wildcraft + Artifice** | Trapper / Alchemist |
| **Artifice + Arcana** | Spellwright / Enchanter |
| **Arcana + Restoration** | Sage / Mystic |
| **Restoration + Unarmed** | Ascetic / Monk |
| **Unarmed + Heavy Arms** | Brawler / Grappler |

### Proficiency

Every character has exactly **nine** independently persisted discipline proficiency values, each initialized to `0`.

- **Range:** `0–999`.
- **Storage type:** `uint16`.
- All nine records are initialized for every character.
- **Missing discipline records are integrity errors**, not implicit zero values.
- The **client** displays proficiency as the stored value divided by ten, with **one decimal place** (`0.0–99.9`).
- **Server-side** comparisons use the original integer values (`0–999`).

| Stored value (`uint16`) | Display value |
|---:|---:|
| `0` | `0.0` |
| `125` | `12.5` |
| `200` | `20.0` |
| `456` | `45.6` |
| `800` | `80.0` |
| `999` | `99.9` |

Proficiency measures accumulated development within a discipline, not a character level or generic XP pool.

### Proficiency Awards

Proficiency advances through meaningful, successfully resolved gameplay outcomes:

- Awards are **fixed and authored per qualifying action**.
- **One award is granted per resolved action**, not per affected target or damage tick.
- The **server authoritatively determines** whether an action qualifies.
- Actions that produce **no meaningful outcome do not qualify**.
- Rewards **do not scale automatically** with damage dealt, healing magnitude, or target strength.
- There are **no pity timers** or artificial progression guarantees.

Examples of qualifying outcomes include:

- Successful attacks.
- Meaningful mitigation.
- Effective healing.
- Successful gathering.
- Tracking discoveries.
- Trap activations.
- Meaningful stealth outcomes.

Final award values, progression pacing, and whether any additional anti-farming rules are needed remain open (see [Section 5.10](#510-m4-implementation-order-status-and-unresolved-decisions)).

## 5.3 Strata, Specialization Capacity, and Discipline Mastery

### Strata

Proficiency is divided into five **Strata**. A discipline's **Stratum** is derived directly from its proficiency value — it is not stored as an independent progression stat:

| Stratum | Proficiency (stored) | Display range |
|---|---:|---:|
| **Novice** | `0–199` | `0.0–19.9` |
| **Apprentice** | `200–399` | `20.0–39.9` |
| **Adept** | `400–599` | `40.0–59.9` |
| **Veteran** | `600–799` | `60.0–79.9` |
| **Elite** | `800–999` | `80.0–99.9` |

### Global Specialization Capacity

A character's **global specialization capacity** is determined by the **highest Stratum reached in any single discipline**:

| Highest Stratum reached | Global capacity |
|---|---:|
| **Novice** | `30` |
| **Apprentice** | `55` |
| **Adept** | `75` |
| **Veteran** | `90` |
| **Elite** | `100` |

This is a **single global capacity shared across the character's entire loadout**, not a separate capacity per discipline. Capacity reaches its maximum (`100`) at proficiency `800` (upon reaching Elite). Additional proficiency beyond `800` continues improving discipline mastery and satisfying discipline requirements/allocations, but does **not** increase specialization capacity.

### Locked Discipline Mastery Catalogue

Each of the nine disciplines grants **two mastery benefits**. Numerical mastery effects scale linearly from proficiency `0` to `999`:

```text
Mastery multiplier = Proficiency / 999
```

At proficiency `999`, the character receives the listed maximum bonus.

| Discipline | Primary mastery | Secondary mastery |
|---|---|---|
| **Heavy Arms** | `+40%` heavy weapon damage | `+25%` armor penetration |
| **Blades** | `+30%` blade damage | `−25%` stamina cost for blade techniques |
| **Unarmed** | Proficiency-scaled unarmed base damage | `−25%` stamina cost for unarmed techniques |
| **Stealth** | Reduced detection likelihood | `+35%` ambush damage from concealment |
| **Marksmanship** | `+30%` ranged weapon damage | Improved ranged attack accuracy |
| **Wildcraft** | Improved gathering and foraging outcomes | `+30%` wilderness technique effectiveness |
| **Artifice** | `+35%` trap and alchemical item potency | Improved repair and coating efficiency |
| **Arcana** | `+35%` spell potency | `−25%` resource cost for arcane spells |
| **Restoration** | `+35%` healing potency | `−25%` resource cost for restoration techniques |

#### Attribute and resource interactions

- **Heavy Arms** damage mastery stacks **additively** with **Might**.
- **Blades** damage mastery stacks **additively** with **Might**.
- **Unarmed** base damage scales with Unarmed proficiency, with **Might** applied afterward.
- **Artifice** alchemical potency stacks **additively** with **Acuity**.
- **Arcana** potency stacks **additively** with **Acuity**.
- **Restoration** healing potency stacks **additively** with **Acuity**.
- **Blades** and **Unarmed** technique cost reductions affect **Stamina**.
- **Arcana** and **Restoration** technique cost reductions affect **Focus**.
- **Stamina** represents physical exertion; **Focus** represents magical effort.
- Basic auto-attacks are **stamina-free**; techniques consume their respective resources.

Explicit exclusions — discipline masteries do **not** introduce:

- Stamina generation from attacks.
- Passive stagger mastery.
- Passive interruption.
- Armor bypass for Unarmed.
- Reactive combat mechanics as mastery effects.

#### Unarmed damage scaling

Unarmed damage must scale its **base damage** with Unarmed proficiency (`Proficiency / 999`), rather than relying exclusively on multiplying a tiny fixed bare-hand damage value. **Might** scaling is applied afterward. The exact Novice and Elite base damage endpoints are not yet finalized (see [Section 5.10](#510-m4-implementation-order-status-and-unresolved-decisions)).

#### Qualitative mastery effects

The following mastery effects are conceptually established, but their exact formulas and numerical values are deferred until their associated systems are implemented:

- **Stealth** detection likelihood.
- **Marksmanship** accuracy.
- **Wildcraft** gathering and foraging outcomes.
- **Artifice** repair and coating efficiency.

## 5.4 Knowledge Discovery and the Knowledge Map

The **Knowledge Atlas** is the radial graph through which characters discover techniques directly. Techniques *are* the discoverable nodes on the Knowledge Atlas—there is no separate `KnowledgeNode` entity or two-step node-then-technique discovery flow.

### Graph Structure & Authoring

Authoritative technique definitions live under `data/techniques/` and use path-derived canonical IDs matching `data/items/`:

- **Pure discipline files:** `data/techniques/<discipline>.json` with header `"discipline": "<discipline>"` → canonical ID `/<discipline>/<id>` (for example, `data/techniques/blades.json` entry `"quick_slash"` → `"/blades/quick_slash"`).
- **Adjacent seam files:** `data/techniques/seams/<seam>.json` with header `"discipline": "<seam>"` → canonical ID `/seams/<seam>/<id>` (for example, `data/techniques/seams/blades__stealth.json` entry `"hamstring"` → `"/seams/blades__stealth/hamstring"`).

The Knowledge Atlas is a map of **actual authored techniques**, not a fixed-slot completion checklist. There is **no fixed technique count** (the former `117`-node / `81` pure + `36` seam target has been retired):

1. **No fixed technique count:** Each discipline and seam gets as many techniques as its gameplay actually warrants.
2. **No placeholder techniques or nodes:** Only real, designed, implementable techniques belong in `data/techniques/`.
3. **Discovery remains graph-based:** Nodes represent actual techniques; edges express relationships and prerequisites rather than mandatory linear chains.
4. **No quota per discipline or seam:** Some disciplines or seams may have more techniques than others.
5. **Expand organically:** New techniques are added as gameplay systems and content justify them.

### Graph Rules

- The Knowledge Atlas is a **graph**, not a linear tree.
- Techniques can list multiple `prerequisite_technique_ids` (always full canonical IDs such as `"/blades/quick_slash"`) and optional `related_technique_ids`, supporting branching and converging hybrid paths.
- **Seam discovery requires practice in both adjacent disciplines** (each requirement `>= 200` / `20.0`).
- **Discovered techniques remain permanently discovered.**
- Discovery is a **single step** (`technique.discover`): the server checks discipline proficiency requirements and prerequisite techniques directly on the technique definition.

```mermaid
flowchart LR
    Slash["/blades/quick_slash"] --> Edge["/blades/edge_alignment (passive)"]
    Slash --> Hamstring["/seams/blades__stealth/hamstring"]
    Distract["/stealth/distract"] --> Hamstring
```

The client Knowledge Atlas preserves radial discipline ordering following the canonical clockwise ring: **Heavy Arms → Blades → Stealth → Marksmanship → Wildcraft → Artifice → Arcana → Restoration → Unarmed → Heavy Arms**.

## 5.5 Techniques and Specialization

**Techniques** are specific capabilities that characters discover on the Knowledge Atlas and choose to **specialize** in. **Specialized means equipped**: a character's selected techniques form their current **loadout**.

### Technique Slots

- A character may equip a maximum of **five (5)** techniques.
- All five slots count toward the same 5-slot limit; passive and sustained techniques occupy a slot and are **not** free additional slots.

### Technique Costs and Discipline Allocations

Each technique defines:

- A **global specialization cost** (charged against global specialization capacity).
- One or more **discipline allocations** (checked against the corresponding discipline proficiencies).
- Its **proficiency requirements** (checked during both discovery and loadout validation).
- Its **prerequisite technique IDs** (`prerequisite_technique_ids`, must be discovered before discovering this technique).

For a **hybrid technique**, its global specialization cost is counted **once**, even when multiple disciplines contribute to its allocations. Each discipline allocation is checked independently against that discipline's proficiency.

**Example — Hybrid technique (illustrative):**

| Property | Value |
|---|---:|
| Global cost | `50` |
| Heavy Arms allocation | `25` |
| Blades allocation | `25` |

This technique consumes **`50` global capacity** (not `100`), while the character must also have sufficient **Heavy Arms** and **Blades** proficiency to cover their respective `25`-point allocations.

### Loadout Validation

A proposed loadout must be validated as a whole against **all six** rules:

1. Every technique has been discovered.
2. All technique proficiency requirements are met.
3. No more than five techniques are equipped.
4. No duplicate techniques.
5. Total global specialization cost does not exceed the character's global specialization capacity.
6. Per-discipline allocations do not exceed the corresponding discipline proficiency.

## 5.6 Loadout Management and Places of Contemplation

Loadouts can only be changed at designated **Places of Contemplation**.

Loadout updates are strictly **atomic**:

- Either the entire proposed configuration is validated (against all rules in [Section 5.5](#loadout-validation)) and accepted, or nothing changes.
- Any validation or persistence failure must preserve the previous loadout.

Partial loadout updates are not supported.

## 5.7 Technique Behavior and Lifecycle

Technique **selection (specialization)**, **activation/triggering**, **sustained state**, **cooldowns**, and **temporary effect lifecycles** are distinct concepts and must not be conflated.

Different techniques follow different execution lifecycles:

- **One-time techniques:** Activate and resolve once.
- **Sustained techniques:** Can be activated and deactivated (for example, to manage cooldowns and activation timing).
- **Passive / reactive techniques:** Operate according to their individual behavior (for example, reacting automatically when a trigger condition occurs or applying an ongoing modifier while equipped).

### Temporary Effects and Independent Lifecycles

Technique effects already applied to a character have lifecycles **independent** of subsequent loadout changes. Changing techniques at a Place of Contemplation never retroactively cancels an already-applied temporary effect.

## 5.8 Equipment and Technique Compatibility

Equipment and technique specialization are independent systems:

- Equipping or removing an item does **not** automatically change the character's loadout.
- Equipment may make a specialized technique **unavailable** until compatible equipment is equipped. For example, a character can keep *Riposte* specialized while equipping an incompatible weapon, but cannot use *Riposte* until compatible equipment is equipped.
- Using equipment can advance discipline proficiency **independently** of technique usage. For example, successfully using an axe can advance *Heavy Arms* proficiency without equipping or activating any technique.

## 5.9 Relationship with Character Attributes

Freelands uses five character attributes rather than conventional RPG attributes (such as Strength, Dexterity, or Intelligence): **Vigor**, **Might**, **Quickness**, **Acuity**, and **Resolve**.

Attributes and disciplines are fundamentally different progression concepts and must not be merged:

- **Attributes** represent **innate character capabilities** allocated at creation (adjustable via respecialization) that influence gameplay calculations.
- **Disciplines** represent **areas of learned mastery** developed through play.

| Attribute | Identity |
|---|---|
| **Vigor** | Health, stamina, physical endurance |
| **Might** | Physical damage, impact, carrying capacity |
| **Quickness** | Action tempo, recovery, evasion |
| **Acuity** | Critical severity, perception, Arcana/Alchemy, healing magnitude |
| **Resolve** | Focus and mental resilience |

### Mechanical Boundaries

- **Vigor** does not grant general damage or armor mitigation.
- **Might** does not exclusively determine attack success and does not govern dodge.
- **Quickness** contributes to **evasion**, though evasion is not exclusively determined by Quickness. Quickness does not directly increase ordinary walking speed, raw physical damage, dodge distance, or first-strike initiative.
- **Acuity** governs critical **severity** (not critical frequency) and does not grant Focus regeneration or blanket crafting quality bonuses.
- **Resolve** does not increase raw damage or directly reduce the potency or periodic damage of mental conditions.
- Relevant **crafting discipline proficiency**, rather than Acuity, determines crafting quality. Potential future interactions between attributes and crafting remain undecided.

### Derived Statistics, Resources, and Combat Baseline

Rules below are categorized explicitly as **Confirmed**, **Provisional** (initial balancing proposals not yet playtest-validated), or **Deferred** (postponed until dependent systems exist).

#### Provisional Derived Stat Formulas

| Attribute | Derived statistic | Provisional formula | At 10 | At 15 | At 25 |
|---|---|---|---:|---:|---:|
| **Vigor** | Maximum Health | `100 + 5 × (Vigor - 10)` | `100` | `125` | `175` |
| **Vigor** | Maximum Stamina | `100 + 2 × (Vigor - 10)` | `100` | `110` | `130` |
| **Vigor** | Stamina regen | `10 + 0.2 × (Vigor - 10)` /s | `10.0/s` | `11.0/s` | `13.0/s` |
| **Might** | Weapon damage multiplier | `1 + W × 0.02 × (Might - 10)` (`W`: Light `0.5`, Standard `1.0`, Heavy `1.5`, None `0.0`) | `1.00×` | `1.05–1.15×` | `1.15–1.45×` |
| **Quickness** | Speed multiplier / duration | `1 + 0.01 × (Quickness - 10)` / `BaseDuration / SpeedMultiplier` | `1.00×` | `1.05×` | `1.15×` |
| **Acuity** | Critical damage multiplier | `1.50 + 0.02 × (Acuity - 10)` | `1.50×` | `1.60×` | `1.80×` |
| **Acuity** | Arcana/Alchemy potency | `1 + 0.02 × (Acuity - 10)` | `1.00×` | `1.10×` | `1.30×` |
| **Resolve** | Maximum Focus | `100 + 4 × (Resolve - 10)` | `100` | `120` | `160` |
| **Resolve** | Focus regen | `2.5 + 0.1 × (Resolve - 10)` /s | `2.5/s` | `3.0/s` | `4.0/s` |
| **Resolve** | Mental condition duration | `1 - 0.02 × (Resolve - 10)` | `1.00×` | `0.90×` | `0.70×` |

- **Confirmed interactions:** Heavy Arms and Blades damage masteries stack **additively** with Might; Unarmed base damage scales with Unarmed proficiency with Might applied afterward; Artifice alchemical, Arcana, and Restoration healing potency masteries stack **additively** with Acuity; critical multipliers do not automatically extend secondary effect durations (such as bleeding).

#### Resource Systems & Visibility

| Resource | Governing attribute | Owning player | Other players | Key rules (Confirmed) |
|---|---|---|---|---|
| **Health** | Vigor | Visible | Visible | Integer (`int32`); represents survival. |
| **Stamina** | Vigor | Visible | Hidden | Physical exertion (dodge, block, heavy/technique actions). Basic auto-attacks never cost or generate Stamina; holding block pauses regen. **Provisional:** `1.5s` post-spend regen delay. |
| **Focus** | Resolve | Visible | Hidden | Mental/Arcana budget. Regenerates continuously without spend delay, while casting, and through ordinary damage; persists across encounters. **Deferred:** `Disrupted` suppression condition and final ability costs. |

#### Damage Calculation Precision

- **Confirmed:** Health is `int32`; internal damage math uses `float64` with **no intermediate rounding**, rounded once via `math.Round` on application, clamped to a minimum of `1` on successful hits.
- **Deferred:** Final weapon base damage values (illustrative ranges only: `8–10` unarmed, `15+` weapons) and exact hidden dice-resolution formulas/probabilities (see [Section 6.3](#63-combat-resolution-hidden-dice-model)).

#### Ordinary Movement & Weight/Encumbrance

- **Confirmed:** Every character shares one baseline walking speed independent of attributes and combat stats. **Grams (`int32`)** are the canonical unit for all weight across data and server logic (clients may format as kg). Both equipped and inventory weight count toward carrying capacity (kept distinguishable). Encumbrance penalizes walking only above capacity and never disables dodging.
- **Provisional curve:** Normal `100%`, Encumbered `90%`, Severely overburdened `75%`.
- **Deferred:** Sprinting, exact carrying-capacity formula, thresholds, penalties, and equipment-weight combat exertion formulas.

#### Unarmed Baseline

- **Confirmed:** Unarmed is one of the nine canonical disciplines (replacing Defense). Empty `MainHand` resolves to a built-in static Unarmed weapon profile (not an inventory item). Base damage scales with Unarmed proficiency (`Proficiency / 999`) with Might applied afterward; Unarmed attacks can crit using Acuity; basic unarmed auto-attacks cost zero Stamina; Unarmed mastery grants no armor bypass or stamina generation.
- **Deferred:** Final Novice/Elite base damage endpoints, attack interval, scaling coefficient, stagger properties, and unarmed gear (hand wraps, knuckles).

#### Architectural Boundaries (Design Responsibility)

- Derived statistics (max resources, regen rates) are separate from runtime resource state (current Health/Stamina/Focus).
- Ordinary movement speed does not live in `AttributesComponent` or `CombatStatsComponent`.
- Public (`Health`) and private (`Stamina`, `Focus`) resource replication must remain distinct.

### Attribute Respecialization

Attributes are not permanently locked to the initial character creation allocation. Players can completely redistribute their attribute points through a designated in-world service:

- Respecialization is offered at designated world locations (initially the city's temple, deferred until the Temple system exists).
- Players redistribute all 25 allocated points across the five attributes using creation bounds (minimum `10`, maximum `25`, total budget `75`).
- The first successful respecialization is free.
- Subsequent successful respecializations are restricted by a **7-day cooldown** (provisional balancing value subject to adjustment after playtesting), measured in real-world elapsed time rather than online playtime.
- The cooldown begins only after a successful respecialization; cancelled or failed attempts do not consume the free opportunity or start a cooldown.
- Respecialization introduces no monetary cost, respecialization currencies, permanent penalties, or partial redistribution restrictions.
- Respecialization must not alter discipline proficiency, discovered knowledge, specialized techniques, or other accumulated character progress.

## 5.10 M4 Implementation Order, Status, and Unresolved Decisions

### Agreed M4 Implementation Order

1. **Disciplines and proficiency** (foundation — required before everything else).
2. **Proficiency awards**.
3. **Knowledge graph and discovery**.
4. **Techniques and specialization**.
5. **Equipment compatibility**.
6. **Client presentation and integration**.

Disciplines and proficiency come before techniques because techniques are **not** required for discipline progression.

### Current Implementation Status

| Category | Status | Details |
|---|---|---|
| Five attributes (`10–25`, sum `75`) & derived stat math | **Implemented** | Persisted in `internal/character` with creation validation, `MaxHealth`/`MaxStamina`/`StaminaRegen`/`MaxFocus`/`FocusRegen`, Might weapon scaling, and Quickness action speed. See [Derived Statistics, Resources, and Combat Baseline](#derived-statistics-resources-and-combat-baseline) for which formulas remain provisional. |
| Attribute respecialization cooldown (`7` days, first free) | **Implemented (domain)** / **Planned (world)** | Enforced in `character.Character.Respecialize`; in-world Temple interaction is deferred until the Temple system exists. |
| Inventory, equipment, weapon profiles, armor mitigation, loot, consumables, merchants | **Implemented** | Server-authoritative item/equipment systems with SQL persistence (`character_items`) and client UI. |
| Nine canonical disciplines & proficiency (`internal/progression`, `character_disciplines`, `DisciplinesComponent`) | **Implemented** | Nine-discipline ring (with **Unarmed** replacing **Defense**), `uint16` `0–999` persistence, strata, specialization capacity, missing-row integrity errors, and ECS attachment. Legacy non-zero `Defense` values are archived in `legacy_character_defense_proficiencies`. |
| Technique discovery, 5-slot loadout, equipment compatibility & Hall of Contemplation | **Implemented** | Server-authoritative catalogue loaded recursively from `data/techniques/` (currently 6 starter techniques; no fixed count or placeholders), 1-step `technique.discover`, atomic `loadout.update`, global capacity and per-discipline allocations, `contemplation_hall` stage + `contemplation.open`. |
| Client Knowledge Atlas, radial 9-discipline wheel, loadout panel & HUD technique bar | **Implemented** | Server-driven via `/api/progression/catalog` (`Cache-Control: no-store`) and `player.progression`, plus bottom-center `TechniqueBar` with Stamina/Focus bars. |
| Discipline mastery effects & combat integration | **Partially implemented** | Formulas live in `mastery.go`. Heavy Arms damage/armor pen, Blades damage/stamina cost, Marksmanship damage, Unarmed stamina cost, and Restoration healing/focus cost are integrated. `GAME_UNARMED_NOVICE_BASE` / `GAME_UNARMED_ELITE_BASE` runtime config exists (unset `0` by default, falling back to built-in `7.5` base damage until endpoints are finalized; when configured, base damage scales linearly and Might applies afterward). Stealth detection/ambush, Marksmanship accuracy, Wildcraft gathering, Artifice traps/alchemy, Arcana spells, and hidden dice combat resolution have no gameplay systems yet (formula-only or qualitative). Seam technique cost reductions apply the single best matching discount without double-dipping. |
| Proficiency awards | **Partially implemented** | Creature kills (`ProficiencyReward`) and effective Restoration technique healing award proficiency. Weapon-hit awards are supported via `AwardTable` (currently disabled `0` in `main.go`). Each action carries an `ActionID` so lethal kills against rewarded creatures do not double-award hit + kill and multi-target events sharing one `ActionID` award at most once per discipline. Gathering, tracking, stealth, trap, mitigation, and consumable-healing paths are not yet wired; final pacing remains open. |
| Technique execution & lifecycles | **Partially implemented** | Weapon strike queueing (with low-stamina/incompatible fallback), instant self-heal, passive weapon damage, unified sustained toggle (`SetSustained`, Focus upkeep with deterministic empty-Focus deactivation, cooldown on activation only, full validation before mutation), and player-death cleanup are implemented. `ActiveTechniqueEffect` timers tick and expire independently of loadout changes via `Technique.Tick`. General reactive technique execution is explicitly rejected (`ErrTechniqueReactiveNotImplemented`) until reactive triggers exist. |

### Explicitly Unresolved Items

The following items remain open design work and must not be silently resolved during implementation or documentation edits:

1. **Exact proficiency award values and progression pacing** (including whether weapon-hit awards should be enabled in `main.go`).
2. **Exact combat resolution formulas and probability distributions** (for the hidden dice-resolution model).
3. **Unarmed Novice and Elite base damage values** (`GAME_UNARMED_NOVICE_BASE` / `GAME_UNARMED_ELITE_BASE` default to `0` fallback until finalized).
4. **Qualitative mastery formulas** for Stealth detection, Marksmanship accuracy, Wildcraft gathering/foraging, and Artifice repair/coating.
5. **Organic expansion of the technique catalogue** across disciplines and seams as supporting gameplay systems are built (no fixed total or per-discipline quota).
6. **General reactive technique execution** (explicitly deferred until reactive triggers exist).
7. **Migration policy for archived legacy `Defense` proficiency rows** (`legacy_character_defense_proficiencies`).

Additional broader progression questions still open:

- Additional discovery sources/triggers for techniques (books, teachers, exploration, experimentation, quests).
- Whether discipline proficiency can ever decrease or reset.
- Broader world placement and access requirements for additional Places of Contemplation beyond the Hall of Contemplation.
- Whether magical affinity ([Section 7.5](#75-magical-affinity)) remains a distinct mechanic.

---

# 6. Combat

## 6.1 Combat Philosophy

Combat is based on player decisions, equipment, discipline proficiency, specialized techniques, and positioning.

There are no fixed combat classes.

Characters specialize through their choice of weapons, attributes, discipline proficiency, specialized techniques, and equipment.

Combat should allow different approaches while maintaining meaningful strengths, weaknesses and counterplay.

## 6.2 Primary Combat Tools

Characters can fight unarmed or equip one active primary combat tool at a time.

Examples include:

- Unarmed fighting (empty main hand, governed by the **Unarmed** discipline).
- Swords.
- Axes.
- Bows.
- Other conventional weapons.
- Grimoires.

A character cannot actively use a conventional weapon and a grimoire simultaneously.

Equipment does not automatically change a character's disciplines or specialized techniques, though the active tool determines which compatible techniques are currently usable and which discipline gains proficiency through use (see [Section 5.8](#58-equipment-and-technique-compatibility)).

## 6.3 Combat Resolution (Hidden Dice Model)

Combat uses **server-side randomized resolution** inspired by tabletop RPG dice mechanics.

Players do **not** see dice, rolls, or probability tables. They experience natural combat variation.

Resolution considers:

- **Attack success.**
- **Evasion.**
- **Damage.**
- **Damage mitigation.**

Attributes, equipment, discipline mastery, attack characteristics, and other relevant factors contribute to these outcomes.

Established resolution principles:

- **Quickness** contributes to **evasion**, but evasion is **not** exclusively determined by Quickness.
- **Attack success** is **not** exclusively determined by Might.
- **Mitigation** is **not** exclusively determined by armor.
- **Heavy Arms** armor penetration affects **armor effectiveness**, not hit accuracy.
- **Marksmanship** accuracy improves the attacker's contribution to the attack/evasion contest.
- **Evasion** remains a meaningful defensive contribution.
- **Basic blocking and defensive capabilities must not require investment in a Defense discipline** (Defense has been removed and replaced by Unarmed).

Exact combat formulas, probability distributions, and damage-resolution details remain **open**. Do not treat any proposed formula as finalized.

## 6.4 Equipment Switching

Players can switch their active combat tool instantly, including during combat.

This provides flexibility when adapting to different enemies or situations.

Equipment weight affects combat handling and animations rather than switch duration.

For example, heavier weapons may have slower attacks and longer recovery periods.

## 6.5 Equipment Durability

Weapons and equipment can wear down through use.

Equipment may eventually break and become unusable until repaired.

This creates additional reasons to carry alternative equipment and gives repair professions an economic purpose.

Exact durability rates, repair costs and equipment damage rules remain open.

## 6.6 Combat Specialization

Combat specializations should create situational advantages rather than global power advantages.

A heavily armored fighter may be resilient but less mobile.

An archer may have range advantages but struggle when enemies close the distance.

A spellcaster may have powerful magical options but depend on suitable equipment, knowledge and resources.

These examples illustrate the intended design philosophy rather than finalized balance rules.

---

# 7. Magic

## 7.1 Magic in the World

Magic is an established part of Freelands, but it is specialized rather than ubiquitous.

People can learn magic through training and study.

Spellcasters require knowledge, practice, specialized tools and potentially magical materials.

Magic should feel like a discipline that takes effort to master rather than an ability automatically available to everyone.

## 7.2 Spellcasting

Active spellcasting requires an equipped grimoire.

The grimoire is a spellcaster's primary combat tool, functioning as an instrument through which magical knowledge and abilities are applied.

It is not necessarily the source of magical power itself.

A character carrying a magical sword or enchanted armor does not automatically gain the ability to cast spells.

## 7.3 Magical Equipment

Any character can use enchanted equipment, provided they meet its physical or equipment requirements.

Examples include:

- Flaming weapons.
- Protective armor.
- Rings that improve perception.
- Amulets with magical properties.
- Other enchanted objects.

Enchanted equipment does not require active spellcasting.

## 7.4 Magic and the World

Magic should have applications beyond combat.

Potential examples:

- Illumination.
- Revealing hidden objects.
- Activating ancient mechanisms.
- Influencing plants.
- Understanding magical creatures.
- Enchanting objects.
- Manipulating certain materials.

These possibilities should emerge naturally as the world and magic system develop.

## 7.5 Magical Affinity

Characters may possess different levels of magical affinity.

Affinity influences magical effectiveness and potential, rather than automatically granting access to a predefined class.

The exact relationship between affinity, attributes, discipline proficiency, knowledge, techniques, and spellcasting — and whether affinity remains a separate concept — remains undecided.

---

# 8. Equipment and Quick-Access Bar

## 8.1 Equipment

Equipment defines a character's capabilities and contributes to their identity.

It includes weapons, armor, accessories, tools and other usable items.

Equipment should provide meaningful trade-offs rather than simply replacing weaker items with universally superior versions.

## 8.2 Quick-Access Action Bar

Characters have a fixed number of quick-access slots.

Players can assign and rearrange items, but the number of slots does not increase through progression or equipment.

The bar supports:

- Consumables.
- Health and stamina potions.
- Food.
- Antidotes.
- Magical scrolls.
- Temporary enchantments.
- Other usable items.

Primary combat tools can be switched through the equipment system.

The exact number of slots and final interface remain open.

---

# 9. Quests and Narrative

## 9.1 Quest Philosophy

Quests should define required outcomes rather than forcing players to follow a single prescribed activity.

For example, a quest requesting ten wolf skins can be completed by:

- Hunting wolves.
- Purchasing skins from other players.
- Trading for the required materials.
- Obtaining the materials through other valid means.

If the player hunts wolves, they gain relevant combat or hunting discipline proficiency.

If they acquire the materials through trade, they gain relevant trading discipline proficiency.

The quest recognizes the outcome, while the underlying activity determines the progression.

## 9.2 Quest Variety

Quests should involve more than collecting items or defeating enemies.

They can include:

- Discoveries.
- Character interactions.
- Decisions.
- Investigations.
- Exploration.
- Crafting.
- Trading.
- Unexpected developments.
- Consequences.

Not every quest objective must have alternative solutions. Some discoveries, for example, should require actually finding the relevant location.

## 9.3 Quest Rewards

Potential rewards include:

- Discipline proficiency progression.
- Money.
- Materials.
- Equipment.
- Recipes.
- Knowledge.
- Access to locations.
- Access to teachers or organizations.
- Reputation and relationships.
- New opportunities.

Quest rewards must not create permanent origin-based advantages at character creation.

## 9.4 Main Narrative

The main narrative should be an invitation, not an obligation.

Players can ignore it for extended periods and still enjoy professions, exploration, trading and other activities.

The game should support satisfying shorter sessions as well as longer adventures.

---

# 10. Professions and Economy

## 10.1 Professions

Noncombat professions are legitimate paths of progression.

Potential professions include:

- Blacksmithing.
- Leatherworking.
- Tailoring.
- Alchemy.
- Woodworking.
- Mining.
- Herbalism.
- Forestry.
- Hunting.
- Fishing.
- Trading.

Professions should have meaningful relationships with one another.

For example:

Hunter → Leatherworker → Merchant → Adventurer.

A player who gathers materials can supply a crafter, who produces equipment that another player purchases.

This creates opportunities for player-driven economic activity.

## 10.2 Player Economy

The economy should encourage interaction and specialization.

Players should be able to acquire goods through their own activities or through other players.

Trading should be a meaningful way to progress rather than simply a way to transfer money.

## 10.3 Economic Philosophy

The initial design direction emphasizes:

- Useful demand for crafted and gathered materials.
- Meaningful reasons for players to trade.
- Opportunities for specialized producers.
- Accessibility for new players.
- Multiple ways to acquire necessary quest and crafting materials.

Detailed market structures, NPC merchants, resource availability and economic balancing remain to be developed.

---

# 11. Multiplayer and Social Systems

## 11.1 Shared World

Freelands is a multiplayer game from its first playable version.

Players share the same world and can encounter one another naturally.

The server is authoritative and responsible for validating gameplay actions and maintaining shared state.

## 11.2 Player Interaction

The world should encourage players to interact through:

- Trading.
- Cooperation.
- Shared exploration.
- Combat.
- Crafting.
- Social activities.

The exact interaction systems will be introduced as the multiplayer foundation develops.

## 11.3 Future Social Features

Potential future systems include:

- Friends.
- Parties.
- Guilds.
- Public and private chat.
- Player trading.
- Cooperative activities.
- Organizations and factions.

These systems are not required for the initial playable prototype.

---

# 12. Housing and Player Property

## 12.1 Player-Owned Housing

Players can eventually purchase their own houses.

Housing provides a personal place in the world and creates another form of long-term progression.

Potential benefits include:

- Secure storage.
- Workshop and crafting facilities.
- Furniture and customization.
- Trophy displays.
- Social spaces.
- A personal residence.

## 12.2 Economic Responsibilities

Owning property has financial responsibilities.

Potential expenses include:

- Purchase price.
- Property taxes.
- Maintenance.
- Optional utilities or services.

Property ownership should be a meaningful choice, not a mandatory progression system.

Players who prefer travelling can use inns or rented rooms without owning property.

## 12.3 Housing Design Principles

Housing should provide meaningful benefits without becoming an unavoidable financial burden.

The exact tax system, ownership rules, storage limits and inactivity policies remain open.

---

# 13. Exploration and World Activities

Exploration is one of the central activities of Freelands.

Players should have reasons to visit places beyond their immediate settlement.

Potential exploration activities include:

- Discovering hidden locations.
- Exploring ruins.
- Finding rare resources.
- Encountering unfamiliar creatures.
- Investigating historical landmarks.
- Discovering new settlements.
- Finding forgotten routes.
- Uncovering local stories and mysteries.

Not every location needs a quest.

Some places should exist simply because they belong in the world.

Discovery should be rewarding in itself.

---

# 14. Creatures and the Natural World

Creatures should have identities beyond their combat statistics.

Their behaviour, habitats, ecology and relationships with the environment should help make them memorable.

Potential creature characteristics include:

- Preferred habitats.
- Behaviour patterns.
- Social structures.
- Defensive responses.
- Hunting behaviour.
- Interactions with other species.
- Relationships with local inhabitants.

The world should not feel like a collection of enemies placed randomly for players to defeat.

Creature design should connect naturally with geography, ecology, culture and regional identity.

Specific species, classifications and creature mechanics remain open.

---

# 15. Visual and Presentation Direction

## 15.1 Camera and Perspective

Freelands uses a 3D isometric presentation.

The camera should provide a clear view of the environment while maintaining a strong sense of depth.

Camera rotation and zoom are potential features to be explored during development.

The final camera projection and controls remain subject to testing.

## 15.2 Art Direction

The visual direction is colourful stylized realism.

The intended appearance combines:

- Believable character proportions.
- Stylized but detailed materials.
- Rich medieval fantasy architecture.
- Lush vegetation.
- Distinctive equipment.
- Carefully composed environments.
- Atmospheric lighting.
- Controlled, vibrant colours.

The game should feel inviting and adventurous without becoming excessively cartoonish.

## 15.3 Environment Design

The world is primarily handcrafted.

Towns, buildings, landmarks, interiors, dungeons, forests, props and points of interest should be deliberately designed and assembled.

Procedural techniques may support placement, variation and environmental detail, but the world itself is not intended to be procedurally generated.

Each region should have a recognizable identity.

---

# 16. Interface and User Experience

The interface should support both desktop and mobile browser experiences.

The initial development focus is desktop, with mobile compatibility considered during interface architecture.

The UI should reinforce the fantasy-adventure identity rather than feeling like a generic web application.

Potential interface elements include:

- Character status.
- Health and stamina.
- Inventory.
- Equipment.
- Quick-access action bar.
- Character progression.
- Disciplines, proficiency, knowledge map, and technique loadout.
- Quest journal.
- World map.
- Trading interface.
- Social interface.

The exact HUD layout, visual language and interaction patterns remain to be designed.

---

# 17. Technical Direction

## 17.1 Architecture

The project uses a client-server architecture.

**Client**
- SvelteKit.
- TypeScript.
- Three.js.

**Server**
- Go.
- Authoritative game simulation.
- WebSocket communication.

The client is responsible for presentation, input and rendering.

The server is responsible for authoritative gameplay state and validation.

## 17.2 Multiplayer Authority

Clients send intentions and requests.

The server validates those requests and determines their results.

Modified clients must not be able to determine authoritative player positions, item ownership, combat outcomes or economic transactions.

## 17.3 Initial Development Scope

The first multiplayer prototype focuses on:

- Server startup.
- Player connections.
- Shared world state.
- Player spawning.
- Authoritative movement.
- State synchronization.
- Player disconnection.

Persistent storage, authentication and gameplay systems are introduced progressively.

---

# 18. Open Source and Licensing

Freelands is intended to be an open-source project.

The project aims to make the following available:

- Client source code.
- Server source code.
- Game logic.
- Development tools.
- Original game assets.

## 18.1 Code License

The selected source code license is Apache License 2.0.

## 18.2 Asset License

Original game assets are intended to use CC0 1.0.

This direction is intended to allow broad reuse and modification.

Third-party assets and contributions must have their own rights and licenses checked before inclusion.

## 18.3 Official and Community Servers

The project will maintain official servers under project control.

Community-hosted modified servers should also be permitted and encouraged.

Security must rely on server-side authority and validation, not secrecy of the client implementation.

---

# 19. Development Principles

The following principles guide future design decisions.

1. **Freedom over predefined classes:** Characters develop through their actions and decisions.
2. **Multiple valid playstyles:** Combat, crafting, gathering, trading and exploration should all matter.
3. **Meaningful progression:** Reward learning, difficulty, discovery and accomplishment.
4. **A coherent world:** Cultures, creatures, geography, history and gameplay should influence one another.
5. **Discovery over exposition:** Let players uncover the world rather than explaining everything upfront.
6. **No chosen-one requirement:** Players are adventurers, not predetermined saviours of the universe.
7. **Player-driven interaction:** Encourage meaningful cooperation and economic relationships.
8. **Accessible onboarding:** Introduce the world and its systems gradually.
9. **Expandable design:** New regions, races, systems and stories should be introduced without requiring the entire world to be defined upfront.
10. **Avoid unnecessary complexity:** Build systems when they solve real gameplay or technical needs.

---

# 20. Initial Development Scope

The initial playable version should not attempt to implement the entire game.

The first objective is to establish a functional multiplayer environment.

## Initial prototype

- Human playable characters.
- Basic character representation.
- Shared multiplayer world.
- Player spawning.
- Authoritative movement.
- Player visibility and synchronization.
- Basic environment and ground.
- Initial camera and controls.

## Subsequent development

After the multiplayer foundation is stable, development can expand into:

- Character creation and persistence.
- Basic combat.
- Equipment and inventory.
- Attributes, disciplines, knowledge discovery, and techniques.
- Gathering and crafting.
- NPCs and interactions.
- Quests.
- Trading.
- Exploration and world content.
- Housing and social systems.

The order and scope of these features will evolve as the prototype is tested.

---

# 21. Open Design Questions

These topics are intentionally not finalized.

| Area | Question |
|---|---|
| World | What is the first starting settlement? |
| Geography | What are the first regions surrounding it? |
| Races | Which additional playable races will eventually exist? |
| Character creation | What appearance customization options are available? |
| Character identity | What are the exact name length limits and allowed character rules? |
| Attributes & derived stats | Provisional formulas are documented in [Section 5.9](#derived-statistics-resources-and-combat-baseline); final balancing and crafting-attribute interactions remain open. |
| Disciplines & proficiency | What are the exact proficiency award values and progression pacing, the migration policy for existing `Defense` data, and can proficiency ever decrease or reset? (See [Section 5.10](#510-m4-implementation-order-status-and-unresolved-decisions).) |
| Mastery & unarmed scaling | What are the Novice and Elite Unarmed base damage endpoints and the qualitative mastery formulas for Stealth detection, Marksmanship accuracy, Wildcraft gathering/foraging, and Artifice repair/coating? (See [Section 5.10](#510-m4-implementation-order-status-and-unresolved-decisions).) |
| Knowledge map & techniques | How should the technique catalogue expand organically as gameplay systems are built (no fixed quota), and what additional discovery sources should exist? (See [Section 5.4](#54-knowledge-discovery-and-the-knowledge-map) and [Section 5.10](#510-m4-implementation-order-status-and-unresolved-decisions).) |
| Places of Contemplation | The Hall of Contemplation serves as the initial town sanctuary; where should additional Places of Contemplation be located and what are their access requirements? |
| Combat | What are the exact hidden dice-resolution formulas, probability distributions, and detailed damage/mitigation rules? (See [Section 6.3](#63-combat-resolution-hidden-dice-model).) |
| Magic | How do affinity, spell knowledge and magical materials interact? |
| Equipment | What are the final equipment slots and durability rules? |
| Quests | How are quest chains and long-term narrative consequences structured? |
| Economy | How do markets, NPC merchants and player trading interact? |
| Housing | How do ownership, taxation and storage work? |
| Multiplayer | How are parties, guilds and world regions organized? |
| Creatures | What are the first regional ecosystems and creature families? |
| Camera | What are the final camera controls and projection? |
| Interface | What is the final HUD and visual design system? |

These questions should be answered when they become relevant to worldbuilding, gameplay design or implementation.

They are not prerequisites for developing the initial multiplayer prototype.

---

# 22. Project Vision

Freelands is a fantasy world players can make their own.

Some will become skilled warriors. Others will master magic, establish businesses, craft equipment, explore forgotten ruins or simply travel between settlements.

Their journeys will be different, even though they share the same world.

The goal is not to create a game where everyone follows the same path.

It is to create a world worth returning to, where players can discover their own place in it.