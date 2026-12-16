-- additive
-- The macOS permission windows a command raised on a machine (node): one row for the command, one item for each window. A row is open
-- while an item waits; agent is NULL when the asking process leads to no agent.
CREATE TABLE macos_asks (
  id INTEGER PRIMARY KEY,
  node TEXT NOT NULL,
  ref TEXT NOT NULL,
  agent TEXT,
  task_id INTEGER,
  command TEXT NOT NULL DEFAULT '',
  since INTEGER NOT NULL,
  ended INTEGER NOT NULL DEFAULT 0,
  UNIQUE(node, ref)
);
CREATE TABLE macos_ask_items (
  ask_id INTEGER NOT NULL REFERENCES macos_asks(id) ON DELETE CASCADE,
  msg TEXT NOT NULL,
  service TEXT NOT NULL,
  name TEXT NOT NULL,
  state TEXT NOT NULL,
  at INTEGER NOT NULL,
  PRIMARY KEY (ask_id, msg)
);
CREATE INDEX macos_ask_items_waiting ON macos_ask_items(state) WHERE state = 'waiting';
INSERT INTO table_changes(name) VALUES('macos_asks');
CREATE TRIGGER tc_macos_asks_i AFTER INSERT ON macos_asks
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'macos_asks'; END;
CREATE TRIGGER tc_macos_asks_u AFTER UPDATE ON macos_asks
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'macos_asks'; END;
CREATE TRIGGER tc_macos_asks_d AFTER DELETE ON macos_asks
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'macos_asks'; END;
INSERT INTO table_changes(name) VALUES('macos_ask_items');
CREATE TRIGGER tc_macos_ask_items_i AFTER INSERT ON macos_ask_items
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'macos_ask_items'; END;
CREATE TRIGGER tc_macos_ask_items_u AFTER UPDATE ON macos_ask_items
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'macos_ask_items'; END;
CREATE TRIGGER tc_macos_ask_items_d AFTER DELETE ON macos_ask_items
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'macos_ask_items'; END;
