CREATE TABLE characters (
    id TEXT PRIMARY KEY NOT NULL,
    account_id TEXT NOT NULL,
    name TEXT NOT NULL,
    name_normalized TEXT NOT NULL UNIQUE,
    vigor INTEGER NOT NULL CHECK (
        vigor BETWEEN 10 AND 25
    ),
    might INTEGER NOT NULL CHECK (
        might BETWEEN 10 AND 25
    ),
    quickness INTEGER NOT NULL CHECK (
        quickness BETWEEN 10 AND 25
    ),
    acuity INTEGER NOT NULL CHECK (
        acuity BETWEEN 10 AND 25
    ),
    resolve INTEGER NOT NULL CHECK (
        resolve BETWEEN 10 AND 25
    ),
    wait_period INTEGER NOT NULL DEFAULT 0,
    last_respecialized_at INTEGER NOT NULL,
    created_at INTEGER NOT NULL,
    FOREIGN KEY (account_id) REFERENCES accounts(id) ON DELETE CASCADE,
    CHECK (
        vigor + might + quickness + acuity + resolve = 75
    )
);
CREATE INDEX idx_characters_account_id ON characters(account_id);