-- Convert standard starter equipment (now max_stack = 10) from individual
-- instances to stackable rows. Unrelated unique items keep their instance_id.

UPDATE character_items
SET instance_id = NULL
WHERE container = 'equipment'
  AND instance_id IS NOT NULL
  AND definition_id IN (
      '/weapons/rusty_dagger',
      '/weapons/worn_shortsword',
      '/weapons/woodcutters_axe',
      '/armor/padded_tunic',
      '/armor/leather_cap',
      '/armor/boiled_leather_jerkin'
  );

CREATE TEMP TABLE tmp_stacked_equipment AS
SELECT
    character_id,
    definition_id,
    CAST(MIN(slot_num) AS TEXT) AS new_slot,
    SUM(quantity) AS total_qty
FROM (
    SELECT
        character_id,
        definition_id,
        CAST(slot AS INTEGER) AS slot_num,
        quantity,
        (ROW_NUMBER() OVER (
            PARTITION BY character_id, definition_id
            ORDER BY CAST(slot AS INTEGER)
        ) - 1) / 10 AS chunk_idx
    FROM character_items
    WHERE container = 'inventory'
      AND instance_id IS NOT NULL
      AND definition_id IN (
          '/weapons/rusty_dagger',
          '/weapons/worn_shortsword',
          '/weapons/woodcutters_axe',
          '/armor/padded_tunic',
          '/armor/leather_cap',
          '/armor/boiled_leather_jerkin'
      )
) grouped
GROUP BY character_id, definition_id, chunk_idx;

DELETE FROM character_items
WHERE container = 'inventory'
  AND instance_id IS NOT NULL
  AND definition_id IN (
      '/weapons/rusty_dagger',
      '/weapons/worn_shortsword',
      '/weapons/woodcutters_axe',
      '/armor/padded_tunic',
      '/armor/leather_cap',
      '/armor/boiled_leather_jerkin'
  );

INSERT INTO character_items (character_id, container, slot, definition_id, instance_id, quantity)
SELECT character_id, 'inventory', new_slot, definition_id, NULL, total_qty
FROM tmp_stacked_equipment;

DROP TABLE tmp_stacked_equipment;
