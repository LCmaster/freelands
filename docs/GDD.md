# FREELANDS
## Game Design Document

**Version:** 0.5  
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

Freelands has **no character levels**, **no generic character XP progression**, and **no predefined character classes**.

Players are not assigned to fixed archetypes such as warrior, mage, archer, or blacksmith. Instead, a character's capabilities are shaped by four distinct, interacting pillars:

1. **Attributes** — innate capabilities allocated at creation and adjustable via respecialization (see [Section 5.9](#59-relationship-with-character-attributes)).
2. **Disciplines & Proficiency** — accumulated practical expertise developed independently through gameplay activities (see [Section 5.2](#52-disciplines-and-proficiency)).
3. **Knowledge Map & Techniques** — discovered knowledge nodes and specialized capabilities selected as an active loadout (see [Sections 5.4](#54-knowledge-discovery-and-the-knowledge-map)–[5.7](#57-technique-behavior-and-lifecycle)).
4. **Equipment** — gear that provides base stats, protection, and determines which specialized techniques are currently usable (see [Section 5.8](#58-equipment-and-technique-compatibility)).

The progression loop is:

**Gameplay → Proficiency → Knowledge Discovery → Specialization → Experimentation → Mastery**

```mermaid
flowchart LR
    Gameplay["Gameplay"] --> Proficiency["Proficiency"]
    Proficiency --> Knowledge["Knowledge Discovery"]
    Knowledge --> Specialization["Specialization"]
    Specialization --> Experimentation["Experimentation"]
    Experimentation --> Mastery["Mastery"]
```

Characters develop independently in different disciplines through relevant gameplay activities. Techniques are capabilities that characters discover and specialize in — they are **not** the foundation of discipline progression. A character can advance discipline proficiency without discovering, equipping, or using techniques.

### Anti-Grind Philosophy

Progression should reward meaningful, varied, and challenging activity rather than repetitive exploitation:

- Low-complexity repetition should not dominate advancement over challenging or varied play.
- Meaningful accomplishments — discovering a resource or location, defeating a dangerous enemy, completing a difficult crafting project, or learning a new knowledge node — deserve greater weight than mindless repetition.
- Non-combat professions and peaceful activities remain first-class paths of progression.

Exact diminishing-returns curves and proficiency award formulas remain unresolved (see [Section 5.10](#510-progression-implementation-status-and-unresolved-decisions)).

## 5.2 Disciplines and Proficiency

Freelands initially defines **nine disciplines**. This count is a deliberate game-design decision and is not intended to be casually expanded.

A **discipline** represents an independent field of practical knowledge and expertise developed through relevant gameplay activities. Disciplines:

- Progress independently of one another.
- Maintain their own persisted proficiency record for each character.
- Provide prerequisites for knowledge discovery and techniques.
- Constrain specialization investments across a character's loadout.
- Remain independent of character attributes, equipment, and character classes.

> [!NOTE]
> **Unresolved documentation item:** Agreed design examples reference **Blades**, **Defense**, and **Heavy Arms**, but the complete canonical list of all nine initial discipline names is not yet recorded in repository documentation and remains to be finalized/recovered. Do not assume legacy illustrative skill names or legacy `Artisanry` references represent the confirmed nine-discipline list.

### Proficiency

Every character has exactly **nine** independently persisted proficiency records, each initialized to `0`.

Proficiency is stored as an integer representing **tenths** (`0 <= proficiency < 1000`), with a maximum stored value of `999`:

| Stored value | Display value |
|---:|---:|
| `0` | `0.0` |
| `125` | `12.5` |
| `200` | `20.0` |
| `456` | `45.6` |
| `800` | `80.0` |
| `999` | `99.9` |

Proficiency represents accumulated practical expertise, not a character level or generic XP pool. Detailed proficiency award formulas, gain probabilities, and progression curves are **unresolved** and are not specified here.

## 5.3 Strata and Specialization Capacity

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

This is a **single global capacity shared across the character's entire loadout**, not a separate capacity per discipline. Capacity reaches its maximum (`100`) at proficiency `800` (upon reaching Elite). Advancing proficiency beyond `800` does not increase global specialization capacity, although higher proficiency continues to satisfy discipline requirements and specialization allocations.

## 5.4 Knowledge Discovery and the Knowledge Map

The **knowledge map** is the system through which characters discover new knowledge and gain access to techniques.

Knowledge is organized into **knowledge nodes** connected as a **graph** rather than a simple linear tree:

- Nodes may have multiple connections and support hybrid progression paths linking different disciplines.
- A node can have requirements spanning multiple disciplines and may also depend on other knowledge nodes.
- **Knowledge discovery** and **technique discovery/eligibility** are distinct concepts.
- A knowledge node's requirements and the requirements of a technique it makes available are **separate checks** and must not be collapsed into one.
- A single technique may potentially be made available through multiple different knowledge nodes.
- Knowledge nodes and techniques are not interchangeable concepts.

For example, a knowledge node may require Blades proficiency `65` and provide access to a technique that independently requires Blades proficiency `65`. Another knowledge node at a higher proficiency threshold may also provide access to that same technique.

```mermaid
flowchart LR
    NodeA["Knowledge Node A (Blades 65)"] --> TechX["Technique X (requires Blades 65)"]
    NodeB["Knowledge Node B (Higher Threshold)"] --> TechX
    NodeC["Hybrid Node (Blades + Defense)"] --> TechY["Hybrid Technique Y"]
    NodeA --> NodeC
```

The exact knowledge map topology, discovery triggers (such as books, teachers, exploration, experimentation, or quests), and permanence rules remain unresolved (see [Section 5.10](#510-progression-implementation-status-and-unresolved-decisions)).

## 5.5 Techniques and Specialization

**Techniques** are specific capabilities that characters discover and choose to **specialize** in. **Specialized means equipped**: a character's selected techniques form their current **loadout**.

### Technique Slots

- A character may specialize in a maximum of **five (5)** techniques.
- All five slots count toward the same 5-slot limit; passive and sustained techniques are **not** free additional slots.
- There is exactly **one (1) passive technique slot**, and it **occupies one of the five available slots**. There is no separate sixth passive slot.

### Technique Costs and Discipline Allocations

Each technique defines:

- A **global specialization cost** (charged against global specialization capacity).
- One or more **discipline allocations** (checked against the corresponding discipline proficiencies).
- Its own **proficiency requirements** (checked independently from knowledge node requirements).
- **Discovery requirements** (must be discovered before specialization).

For a **hybrid technique**, its global specialization cost is charged **only once**, while each of its discipline allocations is checked independently against that discipline's proficiency.

**Example — Hybrid technique:**

| Property | Value |
|---|---:|
| Global cost | `50` |
| Blades allocation | `25` |
| Defense allocation | `25` |

This technique consumes **`50` global capacity** (not `100`), while the character must also have sufficient **Blades** and **Defense** proficiency to cover their respective `25`-point allocations.

### Loadout Validation

A proposed loadout must be validated as a whole against **all six** rules:

1. Every selected technique has been discovered.
2. All technique proficiency requirements are satisfied.
3. No more than five techniques are selected (including at most one in the passive slot within those five).
4. No technique is selected more than once.
5. Total global specialization cost does not exceed the character's global specialization capacity.
6. Total allocation for each discipline does not exceed that discipline's proficiency.

## 5.6 Loadout Management and Places of Contemplation

Characters change their specialized techniques at a **Place of Contemplation**.

Loadout replacement is strictly **atomic**:

- The entire proposed loadout is validated together against all rules in [Section 5.5](#loadout-validation).
- If validation and persistence succeed, the complete replacement is applied.
- If validation or persistence fails, the previous loadout remains unchanged.

Partial loadout updates are not supported.

## 5.7 Technique Behavior and Lifecycle

Technique **selection (specialization)**, **activation/triggering**, **sustained state**, **cooldowns**, and **temporary effect lifecycles** are distinct concepts and must not be conflated.

Different techniques follow different execution lifecycles:

- **Reactive techniques:** Execute automatically when their trigger conditions are met. For example, *Shadow Step* can automatically activate when its triggering condition occurs.
- **Sustained techniques:** Remain active over time and may be manually deactivated so the player can manage cooldowns and activation timing. For example, *Light Orb* can be switched off rather than remaining active continuously.
- **Passive-slot techniques:** Do not all execute automatically or share identical behavior. For example:
  - *Shadow Step* reacts automatically to a trigger.
  - *Light Orb* may require explicit activation to summon it.
  - A blessing-like modifier can apply its attribute bonus while equipped.

### Temporary Effects and Independent Lifecycles

Already-applied temporary effects have lifecycles **independent** of the character's current loadout.

For example, if a character activates *Blessing of the Gods* to gain `+5 Vigor` for 30 seconds and then swaps techniques at a Place of Contemplation while the blessing is active, the active blessing does **not** disappear. Changing the loadout never retroactively cancels an already-applied temporary effect.

## 5.8 Equipment and Technique Compatibility

Equipment and technique specialization are separate systems:

- Equipping or removing an item does **not** automatically change the character's specialized techniques.
- Equipment can determine whether a specialized technique is **currently usable**. For example, a character who specializes in *Riposte* and equips an axe may find *Riposte* unavailable for use if it requires a compatible weapon, yet *Riposte* remains in the loadout.
- Using equipment can advance discipline proficiency **independently** of technique usage. For example, successfully using an axe can advance *Heavy Arms* proficiency without equipping or activating any technique.

## 5.9 Relationship with Character Attributes

Freelands uses five character attributes rather than conventional RPG attributes (such as Strength, Dexterity, or Intelligence): **Vigor**, **Might**, **Quickness**, **Acuity**, and **Resolve**.

Attributes and disciplines are fundamentally different progression concepts and must not be merged:

- **Attributes** represent **innate capabilities** allocated at character creation (adjustable via respecialization) that influence gameplay calculations.
- **Disciplines** represent **accumulated practical expertise** developed through play.

| Attribute | Identity | Primary responsibilities |
|---|---|---|
| **Vigor** | Endurance | Maximum Health, Stamina capacity and regeneration, physical condition resistance (bleeding, physical poison, wounds) |
| **Might** | Force | Physical weapon damage scaling (melee and bow), stagger/posture, carrying capacity |
| **Quickness** | Tempo | Attack tempo, bow draw tempo, casting tempo, recovery and combat responsiveness |
| **Acuity** | Precision | Critical damage severity, perception, Arcana/Alchemy potency (including healing and beneficial magic) |
| **Resolve** | Composure | Focus capacity and regeneration, mental condition duration reduction (fear, confusion, curses, hexes) |

### Mechanical Boundaries

- **Vigor** does not grant general damage or armor mitigation.
- **Might** does not govern hit chance or dodge.
- **Quickness** does not directly increase ordinary walking speed, raw physical damage, dodge distance, or first-strike initiative.
- **Acuity** governs critical **severity** (not critical frequency) and does not grant Focus regeneration or blanket crafting quality bonuses.
- **Resolve** does not increase raw damage or directly reduce the potency or periodic damage of mental conditions.
- Relevant **crafting discipline proficiency**, rather than Acuity, determines crafting quality. Potential future interactions between attributes and crafting remain undecided.

For provisional derived statistic formulas, resource systems (`Health`, `Stamina`, `Focus`), damage precision, movement/encumbrance, and unarmed combat rules, see [Character Attributes, Resources, and Combat Baseline](game-design/character-attributes.md).

### Attribute Respecialization

Attributes are not permanently locked to the initial character creation allocation. Players can completely redistribute their attribute points through a designated in-world service:

- Respecialization is offered at designated world locations (initially the city's temple, deferred until the Temple system exists).
- Players redistribute all 25 allocated points across the five attributes using creation bounds (minimum `10`, maximum `25`, total budget `75`).
- The first successful respecialization is free.
- Subsequent successful respecializations are restricted by a **7-day cooldown** (provisional balancing value subject to adjustment after playtesting), measured in real-world elapsed time rather than online playtime.
- The cooldown begins only after a successful respecialization; cancelled or failed attempts do not consume the free opportunity or start a cooldown.
- Respecialization introduces no monetary cost, respecialization currencies, permanent penalties, or partial redistribution restrictions.
- Respecialization must not alter discipline proficiency, discovered knowledge, specialized techniques, or other accumulated character progress.

## 5.10 Progression Implementation Status and Unresolved Decisions

| Category | Status | Details |
|---|---|---|
| Five attributes (`10–25`, sum `75`) & derived stat math | **Implemented** | Persisted in `internal/character` with creation validation, `MaxHealth`/`MaxStamina`/`StaminaRegen`/`MaxFocus`/`FocusRegen`, Might weapon scaling, and Quickness action speed. See [character-attributes.md](game-design/character-attributes.md) for which formulas remain provisional. |
| Attribute respecialization cooldown (`7` days, first free) | **Implemented (domain)** / **Planned (world)** | Enforced in `character.Character.Respecialize`; in-world Temple interaction is deferred until the Temple system exists. |
| Inventory, equipment, weapon profiles, armor mitigation, loot, consumables, merchants | **Implemented** | Server-authoritative item/equipment systems with SQL persistence (`character_items`) and client UI. |
| Progression types (`Stratum`, `Discipline`, `Proficiency`) | **Work in progress** | Initial Go structs exist in `server/internal/progression/discipline.go`, not yet wired to gameplay, storage, or protocol. |
| Nine disciplines, proficiency persistence, Strata derivation, global capacity | **Agreed design (planned)** | Not yet implemented in server storage, gameplay systems, or client UI. |
| Knowledge map graph & discovery | **Agreed design (planned)** | Not yet implemented. |
| Techniques, 5-slot loadout (incl. 1 passive slot), Places of Contemplation | **Agreed design (planned)** | Not yet implemented. |
| Technique lifecycles (reactive/sustained/passive), independent temporary effects, equipment usability gating | **Agreed design (planned)** | Not yet implemented. |

### Unresolved Design Decisions

The following questions remain genuinely open and must not be assumed settled:

1. **Complete nine-discipline list:** Only *Blades*, *Defense*, and *Heavy Arms* appear in current agreed examples. The remaining discipline names (and whether legacy names such as *Artisanry* are included) are not yet documented in the repository.
2. **Proficiency award rules:** Exact proficiency gain formulas, probabilities, diminishing returns, and anti-grind curves are undecided.
3. **Proficiency reduction/redistribution:** Now that the earlier `300.0` global cap and `UP`/`LOCK`/`DOWN` controls have been discarded, whether discipline proficiency can ever decrease or be reset remains undecided.
4. **Knowledge map details:** Exact graph topology, discovery sources/triggers (books, teachers, exploration, experimentation, quests), and whether discovered knowledge is permanent.
5. **Technique catalogue and balance:** Full technique list, rules for the four non-passive slots, per-technique global costs, discipline allocations, weapon/equipment compatibility requirements, resource costs (Stamina/Focus), and cooldowns.
6. **Places of Contemplation:** World placement, lore framing, and access requirements (e.g., settlements, temples, shrines, wilderness).
7. **Profession and unarmed mapping:** How non-combat professions (crafting, gathering, trading) and unarmed combat map onto the nine initial disciplines.
8. **Magical affinity:** Whether magical affinity ([Section 7.5](#75-magical-affinity)) remains a distinct mechanic or is superseded by disciplines together with Acuity and Resolve.

---

# 6. Combat

## 6.1 Combat Philosophy

Combat is based on player decisions, equipment, discipline proficiency, specialized techniques, and positioning.

There are no fixed combat classes.

Characters specialize through their choice of weapons, attributes, discipline proficiency, specialized techniques, and equipment.

Combat should allow different approaches while maintaining meaningful strengths, weaknesses and counterplay.

## 6.2 Primary Combat Tools

Characters can equip one active primary combat tool at a time.

Examples include:

- Swords.
- Axes.
- Bows.
- Other conventional weapons.
- Grimoires.

A character cannot actively use a conventional weapon and a grimoire simultaneously.

Equipment does not automatically change a character's disciplines or specialized techniques, though the active tool determines which compatible techniques are currently usable and which discipline gains proficiency through use (see [Section 5.8](#58-equipment-and-technique-compatibility)).

## 6.3 Equipment Switching

Players can switch their active combat tool instantly, including during combat.

This provides flexibility when adapting to different enemies or situations.

Equipment weight affects combat handling and animations rather than switch duration.

For example, heavier weapons may have slower attacks and longer recovery periods.

## 6.4 Equipment Durability

Weapons and equipment can wear down through use.

Equipment may eventually break and become unusable until repaired.

This creates additional reasons to carry alternative equipment and gives repair professions an economic purpose.

Exact durability rates, repair costs and equipment damage rules remain open.

## 6.5 Combat Specialization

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
| Attributes & derived stats | Provisional formulas are documented in [character-attributes.md](game-design/character-attributes.md); final balancing and crafting-attribute interactions remain open. |
| Disciplines & proficiency | What is the complete canonical list of the nine initial disciplines, what are the proficiency award formulas/curves, and can proficiency ever decrease or reset? (See [Section 5.10](#510-progression-implementation-status-and-unresolved-decisions).) |
| Knowledge map & techniques | What are the graph topology, discovery sources, full technique catalogue, slot rules for the four non-passive slots, costs/allocations, compatibility rules, and resource costs/cooldowns? (See [Section 5.10](#510-progression-implementation-status-and-unresolved-decisions).) |
| Places of Contemplation | Where are Places of Contemplation located in the world and what are their access requirements? |
| Combat | What are the detailed attack, defence and damage mechanics? |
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