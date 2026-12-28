-- The questions an agent asks a person, in the store of the person whose account runs the agent's session, with the id given by the writer
-- (one count across the stores a device holds: a chat message names the question it answered by it). The store counts its changes in the
-- table_changes made with session_starts, as the board does.
CREATE TABLE prompt_blocks (
  id INTEGER PRIMARY KEY,
  agent TEXT NOT NULL,
  kind TEXT NOT NULL,
  fingerprint TEXT NOT NULL,
  title TEXT NOT NULL,
  panel TEXT NOT NULL,
  detail TEXT NOT NULL,
  answerable INTEGER NOT NULL DEFAULT 1,
  first_seen INTEGER NOT NULL,
  last_seen INTEGER NOT NULL,
  gone_at INTEGER,
  answered_at INTEGER,
  answer_ok INTEGER,
  answer_label TEXT,
  answer_note TEXT,
  answer_by TEXT
);
CREATE INDEX prompt_blocks_agent ON prompt_blocks(agent, gone_at);
CREATE UNIQUE INDEX prompt_blocks_open ON prompt_blocks(agent) WHERE gone_at IS NULL;
INSERT INTO table_changes(name) VALUES('prompt_blocks');
CREATE TRIGGER tc_prompt_blocks_i AFTER INSERT ON prompt_blocks
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'prompt_blocks'; END;
CREATE TRIGGER tc_prompt_blocks_u AFTER UPDATE ON prompt_blocks
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'prompt_blocks'; END;
CREATE TRIGGER tc_prompt_blocks_d AFTER DELETE ON prompt_blocks
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'prompt_blocks'; END;
