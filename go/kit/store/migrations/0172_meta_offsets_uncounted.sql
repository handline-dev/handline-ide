-- additive
-- The token log's read offsets (tokenoffsets:<account>) move on every tick and no watcher reads them: they leave meta's count alone, so a
-- detector that names meta runs when something it reads changed.
DROP TRIGGER tc_meta_i;
DROP TRIGGER tc_meta_u;
DROP TRIGGER tc_meta_d;
CREATE TRIGGER tc_meta_i AFTER INSERT ON meta
  WHEN NEW.name NOT LIKE 'tokenoffsets:%'
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'meta'; END;
CREATE TRIGGER tc_meta_u AFTER UPDATE ON meta
  WHEN NEW.name NOT LIKE 'tokenoffsets:%'
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'meta'; END;
CREATE TRIGGER tc_meta_d AFTER DELETE ON meta
  WHEN OLD.name NOT LIKE 'tokenoffsets:%'
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'meta'; END;
