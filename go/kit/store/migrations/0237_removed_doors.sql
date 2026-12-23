CREATE TABLE removed_doors (
    id INTEGER PRIMARY KEY,
    address TEXT NOT NULL,
    machine INTEGER NOT NULL,
    removed_at INTEGER NOT NULL
);
CREATE INDEX removed_doors_expiry ON removed_doors(removed_at);
CREATE TRIGGER removed_doors_on_delete BEFORE DELETE ON devices
BEGIN
    INSERT INTO removed_doors(address, machine, removed_at)
    VALUES (COALESCE(OLD.address, ''), EXISTS (SELECT 1 FROM nodes WHERE nodes.device = OLD.id), CAST(strftime('%s', 'now') AS INTEGER));
END;
