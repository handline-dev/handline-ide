-- additive
-- An agent's newest event of a kind (db.LastEvent and the like) is found by seeking, not by walking back through all its events.
CREATE INDEX events_agent_kind_id ON events(agent, kind, id);
-- review_levels is counted: an agents.list row carries its agent's review level, so the agents watcher names it.
INSERT INTO table_changes(name) VALUES('review_levels');
CREATE TRIGGER tc_review_levels_i AFTER INSERT ON review_levels
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'review_levels'; END;
CREATE TRIGGER tc_review_levels_u AFTER UPDATE ON review_levels
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'review_levels'; END;
CREATE TRIGGER tc_review_levels_d AFTER DELETE ON review_levels
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'review_levels'; END;
