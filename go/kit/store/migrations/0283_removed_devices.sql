CREATE TABLE removed_devices (
    device TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    removed_at INTEGER NOT NULL
);
CREATE TRIGGER removed_devices_on_delete BEFORE DELETE ON devices
BEGIN
    INSERT OR REPLACE INTO removed_devices(device, name, removed_at)
    VALUES (OLD.id, OLD.name, CAST(strftime('%s', 'now') AS INTEGER));
END;
