CREATE TABLE character_disciplines (
    character_id TEXT PRIMARY KEY NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    heavy_arms   INTEGER NOT NULL DEFAULT 0 CHECK (heavy_arms >= 0 AND heavy_arms < 1000),
    defense      INTEGER NOT NULL DEFAULT 0 CHECK (defense >= 0 AND defense < 1000),
    blades       INTEGER NOT NULL DEFAULT 0 CHECK (blades >= 0 AND blades < 1000),
    stealth      INTEGER NOT NULL DEFAULT 0 CHECK (stealth >= 0 AND stealth < 1000),
    marksmanship INTEGER NOT NULL DEFAULT 0 CHECK (marksmanship >= 0 AND marksmanship < 1000),
    wildcraft    INTEGER NOT NULL DEFAULT 0 CHECK (wildcraft >= 0 AND wildcraft < 1000),
    artifice     INTEGER NOT NULL DEFAULT 0 CHECK (artifice >= 0 AND artifice < 1000),
    arcana       INTEGER NOT NULL DEFAULT 0 CHECK (arcana >= 0 AND arcana < 1000),
    restoration  INTEGER NOT NULL DEFAULT 0 CHECK (restoration >= 0 AND restoration < 1000)
);

INSERT INTO character_disciplines (character_id)
SELECT id FROM characters;
