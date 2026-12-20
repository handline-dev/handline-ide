-- additive
-- The usage poll's next-read times (usage-poll:<account>) and the plan check's (plan_checked:<account>) move on every read and no watcher
-- reads them: they leave cursors' count alone, as the watcher's own stream cursors do, so a detector that names cursors runs when
-- something it reads changed.
DROP TRIGGER tc_cursors_i;
DROP TRIGGER tc_cursors_u;
DROP TRIGGER tc_cursors_d;
CREATE TRIGGER tc_cursors_i AFTER INSERT ON cursors
  WHEN NEW.name NOT LIKE 'stream:%' AND NEW.name NOT LIKE 'usage-poll:%' AND NEW.name NOT LIKE 'plan_checked:%'
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'cursors'; END;
CREATE TRIGGER tc_cursors_u AFTER UPDATE ON cursors
  WHEN NEW.name NOT LIKE 'stream:%' AND NEW.name NOT LIKE 'usage-poll:%' AND NEW.name NOT LIKE 'plan_checked:%'
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'cursors'; END;
CREATE TRIGGER tc_cursors_d AFTER DELETE ON cursors
  WHEN OLD.name NOT LIKE 'stream:%' AND OLD.name NOT LIKE 'usage-poll:%' AND OLD.name NOT LIKE 'plan_checked:%'
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'cursors'; END;
