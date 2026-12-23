-- Archive any non-zero legacy Defense proficiency instead of silently discarding
-- or converting it into Unarmed. Migration semantics for legacy Defense data remain
-- an explicitly unresolved design decision.
CREATE TABLE legacy_character_defense_proficiencies (
    character_id TEXT    PRIMARY KEY NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    defense      INTEGER NOT NULL CHECK (defense >= 0 AND defense < 1000)
);

INSERT INTO legacy_character_defense_proficiencies (character_id, defense)
SELECT character_id, defense
FROM character_disciplines
WHERE defense > 0;

-- Rebuild character_disciplines with the canonical 9 disciplines (Unarmed replacing Defense).
CREATE TABLE character_disciplines_new (
    character_id TEXT    PRIMARY KEY NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    heavy_arms   INTEGER NOT NULL DEFAULT 0 CHECK (heavy_arms >= 0 AND heavy_arms < 1000),
    blades       INTEGER NOT NULL DEFAULT 0 CHECK (blades >= 0 AND blades < 1000),
    stealth      INTEGER NOT NULL DEFAULT 0 CHECK (stealth >= 0 AND stealth < 1000),
    marksmanship INTEGER NOT NULL DEFAULT 0 CHECK (marksmanship >= 0 AND marksmanship < 1000),
    wildcraft    INTEGER NOT NULL DEFAULT 0 CHECK (wildcraft >= 0 AND wildcraft < 1000),
    artifice     INTEGER NOT NULL DEFAULT 0 CHECK (artifice >= 0 AND artifice < 1000),
    arcana       INTEGER NOT NULL DEFAULT 0 CHECK (arcana >= 0 AND arcana < 1000),
    restoration  INTEGER NOT NULL DEFAULT 0 CHECK (restoration >= 0 AND restoration < 1000),
    unarmed      INTEGER NOT NULL DEFAULT 0 CHECK (unarmed >= 0 AND unarmed < 1000)
);

INSERT INTO character_disciplines_new (
    character_id,
    heavy_arms, blades, stealth, marksmanship, wildcraft, artifice, arcana, restoration, unarmed
)
SELECT
    character_id,
    heavy_arms, blades, stealth, marksmanship, wildcraft, artifice, arcana, restoration, 0
FROM character_disciplines;

DROP TABLE character_disciplines;
ALTER TABLE character_disciplines_new RENAME TO character_disciplines;

CREATE TABLE character_discovered_nodes (
    character_id TEXT NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    node_id      TEXT NOT NULL,
    PRIMARY KEY (character_id, node_id)
);

CREATE TABLE character_discovered_techniques (
    character_id TEXT NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    technique_id TEXT NOT NULL,
    PRIMARY KEY (character_id, technique_id)
);

CREATE TABLE character_loadout (
    character_id TEXT    NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    slot         INTEGER NOT NULL CHECK (slot >= 0 AND slot < 5),
    technique_id TEXT    NOT NULL,
    PRIMARY KEY (character_id, slot),
    UNIQUE (character_id, technique_id)
);
