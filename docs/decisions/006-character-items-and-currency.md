# ADR 006: Unified Character Item Ownership (`character_items`) and Currency Item Representation

**Status:** Implemented

## Context

Supporting character inventories, equippable weapons and armor, world item pickups, loot bags, world containers, and merchant transactions raised two persistence design questions on top of [ADR 005](005-sqlite-storage-and-postgres-portability.md):

1. How should character inventory slots and equipped slots be stored without duplicating individual UUID-backed item instances or splitting atomic transfers across tables?
2. How should currency (Gold Coins) be represented, stored, and replicated?

## Decisions

### 1. Unified `character_items` Ownership Table

Persisted in [`0003_create_character_items.sql`](../../server/internal/storage/migrations/0003_create_character_items.sql):

* Both inventory slots and equipment slots live in one `character_items` table discriminated by `container IN ('inventory', 'equipment')`.
* `PRIMARY KEY (character_id, container, slot)` preserves explicit inventory slot indices (`"0"`..`"19"`) and named equipment slots (`"main_hand"`, `"head"`, `"body"`, etc.).
* Stackable entries store `instance_id IS NULL` with `quantity >= 1`. Individual non-stackable items store `instance_id IS NOT NULL` with `quantity = 1`, enforced at the database layer via `CHECK`.
* A partial unique index `idx_character_items_instance_id ON character_items (instance_id) WHERE instance_id IS NOT NULL` guarantees globally across all characters that no individual item instance can occupy two containers or two characters simultaneously.
* `ON DELETE CASCADE` on `character_id` deletes character-owned items cleanly when a character is deleted.
* [`CharacterItemStore`](../../server/internal/storage/item_store.go) translates between `character.ItemRecord` rows and the ECS [`InventoryComponent`](../../server/internal/game/stage/inventory.go) / [`EquipmentComponent`](../../server/internal/game/stage/equipment.go) inside a single database transaction (`SaveCharacterState`), preserving atomic equip/unequip/buy/sell/pickup/loot transfers.

### 2. Currency as a Stackable Item (`/currency/gold_coin`)

* Currency is modeled as a real stackable item (`/currency/gold_coin` with `type: "currency"`, `slot: "none"`, `weight: 0`, `max_stack: 2147483647`, `value: 1`) living directly in regular `InventoryComponent` slots and persisted inside `character_items`.
* Gold coins can be bought/earned from merchants, placed in loot bags and world containers, picked up in the world, and persisted cleanly without a parallel `characters.gold` column.
* Because coin stacks occupy `slots[]` in `player.inventory`, currency balances stay private to the owning session and are summed client-side for HUD/shop display while the server enforces authoritative balances and slot rules on transactions.

## Trade-offs

* **Pros:** Atomic multi-container moves (`inventory` <-> `equipment`), loot/pickup reuse, and currency+item merchant transactions run in one SQL transaction on a single `character_items` ownership table without cross-table joins or orphaned instance tables; `MaxStack == 1` vs `MaxStack > 1` invariants are backed directly by SQL `CHECK` and partial `UNIQUE` constraints.
* **Trade-offs / Deferred:** Replacing a character's rows in `SaveCharacterState` is simple and atomic for a 20-slot bag + 10 equipment slots, though future shared guild banks or housing storage would merit dedicated tables. Persistent world-dropped items remain out of scope and stay decoupled from `character_items`.
