# Character Attributes, Resources, and Combat Baseline

**Status:** Living design specification  
**Scope:** Character attributes, derived statistics, resources, movement, and unarmed combat  
**Related:** [Game Design Document](../GDD.md)

---

## 1. Documentation Principles and Decision Status

This specification consolidates Freelands' design decisions for character attributes, derived statistics, resources, damage calculation precision, movement, unarmed combat, resource visibility, and the architectural boundaries connecting them.

To prevent open balance proposals from being treated as settled rules, every rule in this document is categorized under one of three explicit states:

1. **Confirmed Principles** — design decisions explicitly agreed upon and ready to guide ongoing design and implementation.
2. **Provisional Formulas** — proposed numerical formulas, durations, or balance curves that have not yet been validated through playtesting.
3. **Deferred Mechanics** — decisions deliberately postponed until dependent systems exist; they must not be implemented early or assumed to be finalized.

This document focuses on game design and gameplay rules. Architectural boundaries are included only where they clarify system responsibilities without prescribing new code structures, packages, or interfaces.

---

## 2. Character Attributes

### Confirmed Principles

Freelands defines five character attributes:

| Attribute | Identity | Primary responsibilities |
|---|---|---|
| **Vigor** | Endurance | Maximum Health, Stamina capacity and regeneration, physical condition resistance |
| **Might** | Force | Physical weapon damage scaling, stagger/posture, carrying capacity |
| **Quickness** | Tempo | Attack tempo, bow draw tempo, casting tempo, recovery and combat responsiveness |
| **Acuity** | Precision | Critical damage severity, Arcana/Alchemy potency, including healing and beneficial magic |
| **Resolve** | Composure | Focus capacity and regeneration, mental condition duration reduction |

#### Allocation rules

| Rule | Value |
|---|---:|
| Number of attributes | 5 |
| Starting value per attribute | 10 |
| Minimum attribute value | 10 |
| Maximum attribute value | 25 |
| Points available for distribution | 25 |
| Total allocated attribute points | 75 |

- All five attributes start at `10`.
- Players have `25` points available for distribution, bringing the total allocated attribute sum to `75`.
- Every attribute must remain within `10` to `25` inclusive, and all attributes must satisfy the allocation rules.
- Traditional character levels, generic character XP, and predefined classes are not part of Freelands. Practical discipline proficiency, knowledge discovery, and technique specialization form the character progression system (see [Game Design Document §5](../GDD.md#5-character-progression)).

### Provisional Rules

- **Respecialization cooldown:** Respecialization is associated with a cooldown, provisionally `7` days.

### Deferred Mechanics

- **Respecialization gameplay:** Actual respecialization gameplay is deferred until the Temple system exists.

---

## 3. Derived Statistics and Provisional Formulas

> [!NOTE]
> All numerical formulas and tables in this section are **Provisional Formulas** unless explicitly labeled as confirmed behavioral rules. They represent initial balancing proposals that have not yet been validated through playtesting.

### 3.1 Vigor

#### Provisional Formulas

| Derived statistic | Provisional formula | At 10 | At 15 | At 25 |
|---|---|---:|---:|---:|
| Maximum Health | `MaxHealth = 100 + 5 × (Vigor - 10)` | `100` | `125` | `175` |
| Maximum Stamina | `MaxStamina = 100 + 2 × (Vigor - 10)` | `100` | `110` | `130` |
| Stamina regeneration | `StaminaRegen = 10 + 0.2 × (Vigor - 10)` per second | `10.0/s` | `11.0/s` | `13.0/s` |

#### Confirmed Principles

- Vigor governs resistance to physical conditions, including bleeding, physical poison, and wounds.
- Vigor does **not** provide general damage mitigation.

#### Deferred Mechanics

- Exact physical condition resistance formulas.

---

### 3.2 Might

#### Provisional Formulas

Physical weapon damage scales according to weapon category:

```text
Damage = BaseDamage × [1 + W × 0.02 × (Might - 10)]
```

Where `W` is the weapon's scaling coefficient:

| Scaling category | Provisional `W` | Multiplier at 10 | Multiplier at 15 | Multiplier at 25 |
|---|---:|---:|---:|---:|
| Light | `0.5` | `1.00×` | `1.05×` | `1.15×` |
| Standard | `1.0` | `1.00×` | `1.10×` | `1.30×` |
| Heavy | `1.5` | `1.00×` | `1.15×` | `1.45×` |
| None | `0.0` | `1.00×` | `1.00×` | `1.00×` |

#### Confirmed Principles

- Physical weapon damage uses weapon-specific scaling.
- Might influences stagger/posture and carrying capacity.

#### Deferred Mechanics

- Weapon scaling categories and their assignments to actual weapons remain subject to future weapon design.
- The exact stagger/posture formula and its relationship to damage scaling remain undecided.
- Carrying capacity formula (see [Section 6](#6-movement-and-encumbrance)).

---

### 3.3 Quickness

#### Provisional Formulas

| Derived statistic | Provisional formula | At 10 | At 15 | At 25 |
|---|---|---:|---:|---:|
| Speed multiplier | `SpeedMultiplier = 1 + 0.01 × (Quickness - 10)` | `1.00×` | `1.05×` | `1.15×` |
| Action duration | `ActionDuration = BaseDuration / SpeedMultiplier` | `1.00 × Base` | `~0.95 × Base` | `~0.87 × Base` |

#### Confirmed Principles

- Quickness affects attack tempo, bow draw tempo, casting tempo, recovery time, and combat responsiveness.
- Quickness does **not** directly increase ordinary walking speed, raw physical damage, dodge distance, or first-strike initiative.

---

### 3.4 Acuity

#### Provisional Formulas

| Derived statistic | Provisional formula | At 10 | At 15 | At 25 |
|---|---|---:|---:|---:|
| Critical damage multiplier | `CritMultiplier = 1.50 + 0.02 × (Acuity - 10)` | `1.50×` | `1.60×` | `1.80×` |
| Arcana/Alchemy potency multiplier | `PotencyMultiplier = 1 + 0.02 × (Acuity - 10)` | `1.00×` | `1.10×` | `1.30×` |

#### Confirmed Principles

- Acuity governs critical **severity**, not critical frequency.
- Potency affects magnitude by default, including offensive damage, healing, ward absorption, and buff magnitude.
- Critical multipliers must not automatically increase secondary effects such as bleeding duration.

#### Deferred Mechanics

- Individual abilities may eventually define exceptions to default potency scaling.

---

### 3.5 Resolve

#### Provisional Formulas

| Derived statistic | Provisional formula | At 10 | At 15 | At 25 |
|---|---|---:|---:|---:|
| Maximum Focus | `MaxFocus = 100 + 4 × (Resolve - 10)` | `100` | `120` | `160` |
| Focus regeneration | `FocusRegen = 2.5 + 0.1 × (Resolve - 10)` per second | `2.5/s` | `3.0/s` | `4.0/s` |
| Mental condition duration multiplier | `DurationMultiplier = 1 - 0.02 × (Resolve - 10)` | `1.00×` | `0.90×` | `0.70×` |

#### Confirmed Principles

- Resolve reduces the duration of mental conditions such as fear, confusion, curses, and hexes.
- Resolve does **not** directly reduce the potency or periodic damage of those conditions.

---

## 4. Resource Systems

Freelands uses three primary character resources:

| Resource | Purpose | Governing attribute |
|---|---|---|
| **Health** | Survival | Vigor |
| **Stamina** | Physical exertion | Vigor |
| **Focus** | Mental abilities and longer-term resource budgeting | Resolve |

### 4.1 Health

#### Confirmed Principles

- Represents character survival.
- Maximum Health is determined by Vigor.
- Health is visible to both the owning player and other players.
- Health remains the public character resource.

### 4.2 Stamina

#### Confirmed Principles

Stamina represents tactical physical exertion for actions such as:

- Dodging.
- Blocking.
- Heavy attacks.
- Sprinting (future mechanic).

Rules governing Stamina:

- Basic attacks do **not** consume Stamina.
- Holding block prevents Stamina regeneration.
- Stamina must never prevent ordinary basic attacks.
- Stamina values are private and only visible to the owning player.

#### Provisional Rules

- After spending Stamina, regeneration pauses for a short delay, provisionally `1.5` seconds.

#### Deferred Mechanics

- Sprinting implementation and balance.
- Concrete Stamina costs for combat actions and abilities.

### 4.3 Focus

#### Confirmed Principles

Focus represents a longer-term resource budget for Arcana and other mental abilities.

Rules governing Focus:

- Focus regenerates continuously and slowly.
- Spending Focus does not introduce a regeneration delay.
- Focus regeneration continues while casting.
- Ordinary incoming damage does not interrupt Focus regeneration.
- Focus persists across consecutive encounters.
- Focus values are private and only visible to the owning player.

#### Deferred Mechanics

- A future explicit condition such as `Disrupted` may temporarily suppress Focus regeneration.
- Concrete Focus costs for individual abilities (no proposed ability costs are settled).

---

## 5. Damage Calculation Precision

### Confirmed Principles

- Health remains an integer resource (`int32` in the current implementation).
- Damage calculations use `float64` internally.
- Intermediate attribute multipliers must not be rounded.
- Damage is rounded once when applied to Health using `math.Round`.
- Where an attack successfully deals damage, applied damage is clamped to at least `1`.

### Balance Considerations (Open)

- Floating-point calculations alone do not eliminate integer rounding breakpoints. For example, a final result of `5.25` still rounds to `5`.
- Weapon base damage must be balanced against the `100–175` Health scale so attribute investment produces meaningful differences.
- Ranges such as `8–10` for unarmed and `15+` for weapons have been discussed only as illustrative starting ranges, not confirmed balance decisions.

### Deferred Mechanics

- Final weapon base damage values.

---

## 6. Movement and Encumbrance

### 6.1 Ordinary Walking

#### Confirmed Principles

- Every character shares the same baseline walking speed.
- Attributes do not increase ordinary walking speed.
- Quickness does not affect walking speed.
- Vigor does not affect walking speed.
- Movement speed is independent of combat-stat calculations.

### 6.2 Equipment Weight and Encumbrance

#### Confirmed Principles

- **Grams** are the canonical base unit for all weight across the project. Weight is represented as integer `int32` grams on the server (and in item/world data), while the client may format and display weights as floating-point numbers (such as kilograms).
- Might is responsible for carrying capacity.
- Both equipped equipment and inventory contents contribute to total carried weight.
- Equipped weight and inventory weight must remain distinguishable for future gameplay rules.
- Ordinary intended equipment should not make travel tedious.
- Encumbrance only penalizes movement after exceeding carrying capacity.
- Dodging must not be disabled merely because a character is encumbered.
- If equipment weight later influences combat exertion (such as Stamina costs for physical actions), those effects must derive from actual equipment weight rather than introducing arbitrary Light/Medium/Heavy categories solely for movement.

#### Provisional Balance Proposal

The following walking speed curve is a provisional balance proposal, not a confirmed formula:

| Load state | Walking speed |
|---|---:|
| Normal | `100%` |
| Encumbered | `90%` |
| Severely overburdened | `75%` |

### 6.3 Deferred Mechanics

- Sprinting implementation and balance.
- Exact carrying-capacity formula (deferred until actual item weights exist).
- Exact encumbrance thresholds.
- Exact encumbrance penalties.
- Equipment-specific combat exertion formulas.

---

## 7. Unarmed Combat

### Confirmed Principles

- Every character can fight without owning or equipping a weapon.
- Unarmed combat is represented by a built-in weapon profile.
- An empty `MainHand` resolves to the default Unarmed profile.
- The Unarmed profile is a static combat definition, not an inventory item.
- The combat pipeline operates on a valid weapon profile rather than requiring special handling for a missing weapon throughout the system.
- Unarmed attacks use Might for physical damage scaling.
- Unarmed attacks can critically strike using Acuity for critical severity.
- Basic unarmed attacks do not consume Stamina.

### Deferred Mechanics

- Exact Unarmed base damage.
- Exact attack interval.
- Exact scaling coefficient.
- Exact stagger properties.
- Unarmed discipline/proficiency progression (potential future feature; its identity and relationship to the nine initial disciplines remain open).
- Hand wraps, knuckles, and other future unarmed equipment.

---

## 8. Networking and Resource Visibility

### Confirmed Principles

Resource visibility is a gameplay and protocol rule:

| Resource | Owning player | Other players |
|---|---|---|
| **Health** | Visible | Visible |
| **Stamina** | Visible | Hidden |
| **Focus** | Visible | Hidden |

- Stamina and Focus must not be exposed through public snapshots or broadcasts intended for other players.
- Stamina and Focus must only be replicated to their owning player.

---

## 9. Architectural Boundaries

### Confirmed Responsibilities

The following design boundaries clarify component ownership without prescribing new code structures:

- Derived character statistics are calculated separately from runtime resource state.
- Maximum resource values and regeneration rates are derived statistics.
- Current Health, Stamina, and Focus are runtime resource state.
- Ordinary movement speed does not belong in `AttributesComponent` or `CombatStatsComponent`.
- Weapon profiles provide the combat parameters used by the common combat pipeline.
- Unarmed is a built-in fallback profile, not an equipped item.
- Public and private resource replication must remain distinct.

---

## 10. Summary by Decision Status

### Confirmed Principles

- Five attributes (`Vigor`, `Might`, `Quickness`, `Acuity`, `Resolve`), bounded `10–25`, starting at `10` each, `25` distributable points, `75` total; discipline proficiency, knowledge discovery, and technique specialization (not traditional levels/XP) form the progression system.
- Non-goals and scopes for each attribute (Vigor grants no general mitigation; Quickness grants no walking speed, raw damage, dodge distance, or first-strike initiative; Acuity governs crit severity rather than crit frequency and crit multipliers do not automatically extend secondary effect durations; Resolve reduces mental condition durations rather than potency or periodic damage).
- Three resources (`Health`, `Stamina`, `Focus`): basic attacks never cost Stamina and Stamina never blocks basic attacks; block prevents Stamina regen; Focus regenerates continuously without spend delay, continues while casting, is uninterrupted by ordinary damage, and persists across encounters.
- Precision: `int32` Health, `float64` internal damage calculation, no intermediate rounding, single `math.Round` on application, minimum `1` damage on successful hits.
- Shared baseline walking speed independent of attributes and combat-stat calculation; all weight across data and server logic is represented in integer grams (`int32`) with optional floating-point presentation on the client; encumbrance penalizes movement only above Might-based capacity without disabling dodge; future exertion scaling derives from actual equipment weight.
- Unarmed uses a built-in static fallback profile when `MainHand` is empty, scaling with Might and Acuity crit severity with zero Stamina cost on basic attacks.
- Health is public; Stamina and Focus are private to the owning player in gameplay and protocol replication; derived stats, runtime resources, movement speed, weapon profiles, and public/private replication keep clear ownership boundaries.

### Provisional Formulas and Proposals

- `7`-day respecialization cooldown.
- Vigor formulas: `MaxHealth`, `MaxStamina`, `StaminaRegen`.
- Might weapon scaling formula and Light (`0.5`), Standard (`1.0`), Heavy (`1.5`), None (`0.0`) scaling coefficients.
- Quickness `SpeedMultiplier` and `ActionDuration` formulas.
- Acuity `CritMultiplier` and `PotencyMultiplier` formulas.
- Resolve `MaxFocus`, `FocusRegen`, and mental condition `DurationMultiplier` formulas.
- `1.5`-second post-spend Stamina regeneration delay.
- Illustrative weapon damage starting ranges (`8–10` unarmed, `15+` weapons).
- Encumbered walking speed curve (`100%` Normal, `90%` Encumbered, `75%` Severely overburdened).

### Deferred Mechanics

- Respecialization gameplay (waiting on the Temple system).
- Physical condition resistance formulas.
- Weapon scaling category definitions/assignments and final weapon base damages.
- Might stagger/posture formula and relationship to damage scaling.
- Individual ability potency exceptions, concrete Stamina/Focus ability costs, and `Disrupted` Focus suppression condition.
- Sprinting implementation and balance.
- Carrying capacity formula, exact encumbrance thresholds/penalties, and equipment-weight combat exertion formulas.
- Unarmed base damage, attack interval, scaling coefficient, stagger properties, future unarmed discipline/proficiency progression, and future unarmed gear (hand wraps, knuckles).
