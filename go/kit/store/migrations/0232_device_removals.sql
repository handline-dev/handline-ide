CREATE TABLE device_removals (
    token_hash TEXT PRIMARY KEY,
    device TEXT NOT NULL,
    person TEXT NOT NULL,
    node TEXT,
    machine TEXT,
    account_device TEXT,
    remover TEXT NOT NULL,
    by_name TEXT NOT NULL,
    removed_at INTEGER NOT NULL
);
CREATE INDEX device_removals_expiry ON device_removals(removed_at);
