-- additive
-- office_layouts: a team office as arranged in the town (go/internal/office). workspace is a workspaces id; layout is the arranged
-- layout as JSON (contract OfficeLayout), NULL while nobody arranged it; offered the layout the app last drew for it then, which the
-- first change starts from; version counts its changes, offers and resets, and reset is the version of the last reset, which no change
-- made before it is undone across. change, by and said are the last change's, for the office.changed event.
CREATE TABLE office_layouts (
  workspace INTEGER PRIMARY KEY,
  version INTEGER NOT NULL DEFAULT 0,
  reset INTEGER NOT NULL DEFAULT 0,
  layout TEXT,
  offered TEXT,
  change INTEGER,
  by TEXT NOT NULL DEFAULT '',
  said TEXT NOT NULL DEFAULT '',
  at INTEGER NOT NULL DEFAULT 0
);
-- office_changes: each change to an office: its ops as sent (a JSON list of contract OfficeOp) and touched, each piece it touched as
-- it was and became, which an undo puts back. undoes is the change it took back; undone_by the change that took it back.
CREATE TABLE office_changes (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  workspace INTEGER NOT NULL,
  version INTEGER NOT NULL,
  by TEXT NOT NULL,
  at INTEGER NOT NULL,
  ops TEXT NOT NULL,
  touched TEXT NOT NULL,
  said TEXT NOT NULL DEFAULT '',
  undoes INTEGER,
  undone_by INTEGER
);
CREATE INDEX office_changes_workspace ON office_changes(workspace, id);
INSERT INTO table_changes(name) VALUES('office_layouts');
CREATE TRIGGER tc_office_layouts_i AFTER INSERT ON office_layouts
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'office_layouts'; END;
CREATE TRIGGER tc_office_layouts_u AFTER UPDATE ON office_layouts
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'office_layouts'; END;
CREATE TRIGGER tc_office_layouts_d AFTER DELETE ON office_layouts
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'office_layouts'; END;
