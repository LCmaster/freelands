# Freelands Server Codebase Organization

This document defines the target package layout, dependency rules, naming conventions, and file-size guardrails for `server/internal/`. It is the permanent architectural reference for keeping the server comprehensible, modular, and free of god files.

---

## 1. Goals & Core Principles

1. **Strict Acyclic Layering:** Every Go package has one clear responsibility and dependencies flow strictly downward. No circular imports, no upward references into `game/`.
2. **Direct Package Ownership (No Permanent Alias Shims):** Core primitives live in dedicated packages (`ecs`, `spatial`) and callers import them directly (`ecs.Store`, `spatial.Vec3`, `spatial.Transform`). Do not maintain permanent re-export type aliases in `stage/`.
3. **Feature-Aligned Vertical Naming:** Across boundary layers (`protocol/`, `game/events/`, `network/`, `game/`), every gameplay feature uses the exact same domain name suffix (`stage`, `combat`, `dialogue`, `inventory`, `merchant`, `progression`, `quest`). Finding every file for a feature takes one glance.
4. **Domain Handler Isolation:** Instead of one monolithic `router` struct with 40+ methods, each feature has its own small handler struct that depends only on a slim shared `routerContext` plus its own domain systems and stores — never on the entire `Game` struct.
5. **Preserve the Single-Threaded Tick Loop:** Reorganizing files and structs never alters the authoritative single-threaded simulation loop, event ordering, or wire protocol.

---

## 2. Package Dependency Graph

```mermaid
flowchart TD
    %% Foundation
    ecs["internal/game/ecs\n(EntityID, Component, Store, Query)"]
    spatial["internal/game/spatial\n(Vec3, Quat, Transform, Bounds,\nCollision, Traversal, NavGrid)"]

    %% Domain leaf catalogs
    leaf["Domain Leaf Packages\n(item, character, dialogue,\nquest, progression, logger, events)"]

    %% Stage runtime & data
    stage["internal/game/stage\n(Stage, components_*.go,\nloader_*.go, AIWorld, inventory/equipment)"]

    %% Simulation systems
    sys_world["internal/game/systems/world\n(movement, door, respawn)"]
    sys_combat["internal/game/systems/combat\n(attack, damage, technique,\nweapon, resource_regen, ai)"]
    sys_npc["internal/game/systems/npc\n(npc_ai, dialogue, quest, merchant)"]
    sys_items["internal/game/systems/items\n(loot, pickup, consumable)"]

    %% Orchestration & Transport
    game_events["internal/game/events\n(internal game event contracts)"]
    game["internal/game\n(Game, runtime, routerContext,\nhandler_*.go, subscriptions, tick_sync)"]
    protocol["internal/protocol\n(WS wire envelopes & payloads_*.go)"]
    network["internal/network\n(HTTP/WS server, routes, lifecycle,\nadapter_*.go)"]

    %% Edges (strictly acyclic, downward)
    spatial --> ecs
    stage --> ecs
    stage --> spatial
    stage --> leaf

    sys_world --> ecs
    sys_world --> spatial
    sys_world --> stage

    sys_combat --> ecs
    sys_combat --> spatial
    sys_combat --> stage
    sys_combat --> leaf

    sys_npc --> ecs
    sys_npc --> spatial
    sys_npc --> stage
    sys_npc --> sys_world
    sys_npc --> leaf

    sys_items --> ecs
    sys_items --> spatial
    sys_items --> stage
    sys_items --> leaf

    game --> stage
    game --> sys_world
    game --> sys_combat
    game --> sys_npc
    game --> sys_items
    game --> game_events
    game --> leaf

    network --> protocol
    network --> game_events
    network --> leaf
```

### Dependency Rules

| Layer | May Import | Must Never Import |
|---|---|---|
| `internal/game/ecs` | stdlib (`iter`, `reflect`), `google/uuid` | Any other `internal/` package |
| `internal/game/spatial` | stdlib, `ecs`, `qmuntal/gltf` | `stage`, `systems/*`, `game`, `network`, `protocol` |
| `internal/game/stage` | `ecs`, `spatial`, domain leaf catalogs | `systems/*`, `game`, `network`, `protocol` |
| `internal/game/systems/world` | `ecs`, `spatial`, `stage`, domain leaf catalogs | `combat`, `npc`, `items`, `game`, `network` |
| `internal/game/systems/combat` | `ecs`, `spatial`, `stage`, domain leaf catalogs | `world`, `npc`, `items`, `game`, `network` |
| `internal/game/systems/items` | `ecs`, `spatial`, `stage`, domain leaf catalogs | `world`, `combat`, `npc`, `game`, `network` |
| `internal/game/systems/npc` | `ecs`, `spatial`, `stage`, `systems/world`, domain leaf catalogs | `combat`, `items`, `game`, `network` |
| `internal/game` | `ecs`, `spatial`, `stage`, `systems/*`, `game/events`, domain leaf catalogs | `network`, `protocol` |
| `internal/protocol` | stdlib | Any game/network/storage package |
| `internal/game/events` | stdlib, `google/uuid` | `stage`, `systems/*`, `game`, `network` |
| `internal/network` | `protocol`, `game/events`, `network/events`, domain leaf catalogs | `stage`, `systems/*`, `game` |

---

## 3. Target Directory & File Map

### `internal/game/ecs/`
- `ecs.go` — `EntityID`, `Component`, `Store`, typed pools, `Set`/`Get`/`Has`/`Remove`, `Comp`, `Query`
- `ecs_test.go` — unit tests for store, queries, and entity lifecycle

### `internal/game/spatial/`
- `vec3.go` / `transform.go` — `Vec3`, `Quat`, `Transform` (implements `ecs.Component`), `NewTransform`
- `bounds.go` — `Bounds` (explicit `MinX`/`MaxX`/`MinZ`/`MaxZ`, `Clamp`, `Contains`, `Inset`)
- `collision.go` — `CollisionWorld`, `StaticCollider`, `LoadCollisionGLB`, cylinder/box checks
- `traversal.go` — `TraversalWorld`, `TraversalSurface`, `TraversalSeam`, `LoadTraversalGLB`
- `navgrid.go` — `NavGrid`, `BuildNavGrid`, `FindPath`, `FindNearestWalkable`
- `collision_test.go`, `traversal_test.go`, `navgrid_test.go`

### `internal/game/stage/`
- **Components (domain-grouped):**
  - `components_core.go` — `EntityKind`, `IdentityComponent`, `HierarchyComponent`, `TraversalSurfaceComponent`, `MovementComponent`, `SpawnOriginComponent`, `RespawnComponent`
  - `components_combat.go` — `HealthComponent`, `StaminaComponent`, `FocusComponent`, `AttributesComponent`, `DeathComponent`, `AttackableComponent`, `AttackComponent`, `AttackCooldownComponent`, `AttackStatsComponent`, `TargetComponent`, `ConsumableCooldownComponent`
  - `components_progression.go` — `DisciplinesComponent`, `ProgressionComponent`, `QuestComponent`, `ContemplationComponent`
  - `components_world.go` — `InteractableComponent`, `DoorComponent`, `LockComponent`, `PortalComponent`, `DialogueComponent`
  - `components_ai.go` — `AIBehaviorComponent`, `AIStateComponent`, `NPCRoutineComponent`, `NPCInteractionLockComponent`
  - `components_items.go` — `ItemComponent`, `LootContainerComponent` (alongside existing `inventory.go`, `equipment.go`)
  - `components_registry.go` — `newComponentRegistry`, `registerDataComponent`, `applyComponents`
- **Stage runtime:**
  - `stage.go` — `Stage` struct, `StageID`, `New`, `IsActive`, bounds delegation
  - `stage_spawns.go` — `SpawnSource`, spawn points, `Populate`
  - `stage_entities.go` — entity/item/NPC spawning, hierarchy, `WorldTransform`
  - `stage_players.go` — player add/remove/sync
  - `stage_interactables.go` — `ResolveInteractable`, door/elevation checks
- **Loader:**
  - `loader.go` — `Catalog`, `LoadCatalog`, `ResolveDataDir`, `Duration`, `decodeStrictJSON`
  - `loader_archetypes.go` — `loadArchetypes`, `ArchetypeDef`
  - `loader_stage.go` — `loadStageFile`, `StageFile`
  - `loader_validation.go` — `ValidateDialogueReferences`, `validateNPCRoutines`, hierarchy cycle checks
- **AI world & shared files:**
  - `ai_world.go` — `PointOfInterest`, `PatrolRoute`, `AIWorld`, `BuildAIWorld`, slot reservation
  - `errors.go`, `event_bus.go`, `events.go`, `inventory.go`, `equipment.go`
- **Tests:** `ai_world_test.go`, `coastal_stage_contract_test.go`, `equipment_test.go`, `inventory_test.go`, plus domain-split `stage_test.go` files.

### `internal/game/systems/`
- `world/` — `movement.go`, `door.go`, `respawn.go` (+ tests)
- `combat/` — `attack.go`, `damage.go`, `technique.go`, `weapon.go`, `resource_regen.go`, `ai.go` (+ tests)
- `npc/` — `npc_ai.go`, `dialogue.go`, `quest.go`, `merchant.go` (+ tests)
- `items/` — `loot.go`, `pickup.go`, `consumable.go` (+ tests)

### `internal/game/`
- **Core runtime:**
  - `game.go` — `Game` struct, `Options`, `New`, `Start`
  - `runtime.go` — `Run`, `step`, `Stop`/`EmergencyStop`, `failFatal`, `finalizeShutdown`, `enqueue*`, `drain*`
  - `subscriptions.go` — `subscribeLocked` and stage event bus wiring
  - `proficiency.go` — attack, kill, and heal proficiency award logic
  - `tick_sync.go` — `validateActiveDialogues`, `syncContemplationZones`, `broadcastSnapshots`
  - `inbox.go`, `lifecycle.go`, `sessions.go`, `snapshot.go`, `transitions.go`
  - `player_items.go`, `player_progression.go`, `player_quests.go`
- **Domain handlers (replacing monolithic `router.go`):**
  - `router.go` — thin facade composing `routerContext` + domain handler structs
  - `router_context.go` — shared `routerContext` (`bus`, `sessions`, `stages`, `tick`, `requireActiveStage`, `stageRecipients`, `reject`, `rejectDomainErr`, `persistOrRollback`)
  - `handler_stage.go` — `stageLoaded`, `chat`, `move`, `door.open`/`door.close`
  - `handler_combat.go` — `target.attack`
  - `handler_dialogue.go` — `npc.talk`, `dialogue.choose`, `dialogue.close`, dialogue lock helpers
  - `handler_inventory.go` — `item.pickup`, `equip`/`unequip`, `use`, `drop`, `container.open`/`take`
  - `handler_merchant.go` — `merchant.open`/`buy`/`sell`
  - `handler_progression.go` — `contemplation.open`, `technique.discover`/`toggle`/`use`, `loadout.update`
  - `handler_quest.go` — `quest.accept`/`abandon`/`complete`, quest notification helpers
- **Tests:** `dialogue_test.go`, `dialogue_quest_test.go`, `inbox_test.go`, `npc_ai_integration_test.go`, `progression_test.go`, `quest_test.go`, plus split `game_test.go` (`game_lifecycle_test.go`, `game_combat_test.go`, `game_inventory_test.go`, `game_merchant_test.go`, `game_movement_test.go`, `game_test_helpers_test.go`).

### `internal/protocol/`
- `protocol.go`, `actions.go`, `errors.go`
- `payloads_stage.go`, `payloads_combat.go`, `payloads_dialogue.go`, `payloads_inventory.go`, `payloads_merchant.go`, `payloads_progression.go`, `payloads_quest.go`

### `internal/game/events/`
- `events.go` (shared types & rejection codes)
- `stage.go`, `combat.go`, `dialogue.go`, `inventory.go`, `merchant.go`, `progression.go`, `quest.go`

### `internal/network/`
- **Server:** `network.go` (`Network` struct, `Options`, `New`), `routes.go` (HTTP mux & middleware), `lifecycle.go` (`Start`, `Stop`, graceful shutdown)
- **Adapter:** `adapter.go` (struct, `Register`, dispatch) + `adapter_stage.go`, `adapter_combat.go`, `adapter_dialogue.go`, `adapter_inventory.go`, `adapter_merchant.go`, `adapter_progression.go`, `adapter_quest.go`
- **Existing focused handlers:** `auth.go`, `character_handler.go`, `client.go`, `cors.go`, `health.go`, `hub.go`, `info.go`, `logging.go`, `progression_handler.go`, `stage_assets_handler.go`, `ws_handler.go`
- **Tests:** domain-split `adapter_*_test.go`, `network_test.go`, `stage_assets_test.go`

---

## 4. Uniform Domain Naming Matrix

| Domain | `protocol/` | `game/events/` | `network/` | `game/` | `systems/` | `stage/` |
|---|---|---|---|---|---|---|
| Stage / World | `payloads_stage.go` | `stage.go` | `adapter_stage.go` | `handler_stage.go` | `world/` | `stage.go`, `components_world.go` |
| Combat | `payloads_combat.go` | `combat.go` | `adapter_combat.go` | `handler_combat.go` | `combat/` | `components_combat.go` |
| Dialogue | `payloads_dialogue.go` | `dialogue.go` | `adapter_dialogue.go` | `handler_dialogue.go` | `npc/dialogue.go` | `components_world.go` |
| Inventory / Items | `payloads_inventory.go` | `inventory.go` | `adapter_inventory.go` | `handler_inventory.go` | `items/` | `components_items.go`, `inventory.go`, `equipment.go` |
| Merchant | `payloads_merchant.go` | `merchant.go` | `adapter_merchant.go` | `handler_merchant.go` | `npc/merchant.go` | `components_world.go` |
| Progression | `payloads_progression.go` | `progression.go` | `adapter_progression.go` | `handler_progression.go` | `combat/technique.go`, `combat/resource_regen.go` | `components_progression.go` |
| Quest | `payloads_quest.go` | `quest.go` | `adapter_quest.go` | `handler_quest.go` | `npc/quest.go` | `components_progression.go` |

---

## 5. File-Size & God-Struct Guardrails

- **Target file size:** `150–350 LoC` per non-test Go file.
- **Soft cap:** `400 LoC` — consider splitting when adding a new responsibility.
- **Hard review trigger:** `>500 LoC` — must split before merging unless the file is generated code or a single cohesive state machine.
- **Handler dependency rule:** Domain handlers receive `*routerContext` plus only the specific systems and stores they actually call — never `*Game`.
- **Component rule:** Every new ECS component goes into its matching `components_<domain>.go` file and is registered in `components_registry.go` if JSON-authored.
- **Test co-location rule:** Split test files along the same domain boundaries whenever a test file exceeds `~500 LoC`.

---

## 6. "Adding a New Gameplay Feature" Checklist

When introducing a new feature domain (e.g. `crafting`):

1. **Wire DTOs:** Add `server/internal/protocol/payloads_crafting.go` (and action constants in `actions.go`).
2. **Internal Events:** Add `server/internal/game/events/crafting.go` for request/result events.
3. **ECS Components:** Add `server/internal/game/stage/components_crafting.go` (register JSON-authored components in `components_registry.go`).
4. **System Logic:** Place the system in the matching `systems/{world,combat,npc,items}/` sub-package (or create a new acyclic sub-package if truly distinct).
5. **Handler:** Add `server/internal/game/handler_crafting.go` with a small `craftingHandler` struct depending only on `*routerContext` and its own systems/stores; mount it in `router.go` and subscribe in `subscriptions.go`.
6. **Network Adapter:** Add `server/internal/network/adapter_crafting.go` translating between `protocol` payloads and `game/events`.
7. **Tests:** Add focused unit/integration tests alongside each new domain file and keep every new file under `400 LoC`.
