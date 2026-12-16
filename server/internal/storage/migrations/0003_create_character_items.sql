ALTER TABLE characters ADD COLUMN gold INTEGER NOT NULL DEFAULT 0 CHECK (gold >= 0);

CREATE TABLE character_items (
    character_id  TEXT    NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    container     TEXT    NOT NULL CHECK (container IN ('inventory', 'equipment')),
    slot          TEXT    NOT NULL,
    definition_id TEXT    NOT NULL,
    instance_id   TEXT,
    quantity      INTEGER NOT NULL,

    PRIMARY KEY (character_id, container, slot),

    CHECK (
        (instance_id IS NULL AND quantity >= 1)
        OR
        (instance_id IS NOT NULL AND quantity = 1)
    )
);

CREATE UNIQUE INDEX idx_character_items_instance_id
    ON character_items (instance_id)
    WHERE instance_id IS NOT NULL;
