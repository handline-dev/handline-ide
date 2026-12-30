-- additive
-- The spells of slow requests the daemon recorded while the setting slow_watch was on, the newest 20 (hl daemon slow). ended_at is null
-- while a spell is on; data is the rest of it as JSON (go/internal/slowwatch).
CREATE TABLE slow_spells (
    id INTEGER PRIMARY KEY AUTOINCREMENT,
    ended_at INTEGER,
    data TEXT NOT NULL
);
INSERT INTO table_changes(name) VALUES('slow_spells');
CREATE TRIGGER tc_slow_spells_i AFTER INSERT ON slow_spells
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'slow_spells'; END;
CREATE TRIGGER tc_slow_spells_u AFTER UPDATE ON slow_spells
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'slow_spells'; END;
CREATE TRIGGER tc_slow_spells_d AFTER DELETE ON slow_spells
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'slow_spells'; END;
