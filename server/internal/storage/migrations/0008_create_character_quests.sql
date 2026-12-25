CREATE TABLE character_quests (
    character_id   TEXT    NOT NULL REFERENCES characters(id) ON DELETE CASCADE,
    quest_id       TEXT    NOT NULL,
    status         TEXT    NOT NULL CHECK (status IN ('active', 'completed', 'abandoned')),
    reward_granted INTEGER NOT NULL DEFAULT 0 CHECK (reward_granted IN (0, 1)),
    accepted_at    TEXT    NOT NULL,
    updated_at     TEXT    NOT NULL,
    completed_at   TEXT,
    abandoned_at   TEXT,

    PRIMARY KEY (character_id, quest_id),

    CHECK (
        (status = 'completed' AND completed_at IS NOT NULL)
        OR
        (status <> 'completed')
    )
);

CREATE TABLE character_quest_objectives (
    character_id TEXT    NOT NULL,
    quest_id     TEXT    NOT NULL,
    objective_id TEXT    NOT NULL,
    progress     INTEGER NOT NULL DEFAULT 0 CHECK (progress >= 0),

    PRIMARY KEY (character_id, quest_id, objective_id),

    FOREIGN KEY (character_id, quest_id)
        REFERENCES character_quests (character_id, quest_id)
        ON DELETE CASCADE
);
