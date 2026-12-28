-- The requests that belong to one person (their says with their agents), in their store beside the board's own requests table
-- (board_requests). The id is given by the writer, one count across the board and every store, so a task's from_request and
-- task_requests name a row whichever store holds it. The store counts its changes in the table_changes made with session_starts, as the
-- board does.
CREATE TABLE requests (
  id INTEGER PRIMARY KEY,
  ts INTEGER NOT NULL,
  requester TEXT NOT NULL,
  target TEXT NOT NULL,
  body TEXT NOT NULL,
  kind TEXT,
  chain_depth INTEGER NOT NULL DEFAULT 0,
  parent_id INTEGER,
  chain_id TEXT,
  state TEXT NOT NULL DEFAULT 'queued',
  queue_order REAL,
  delivered_at INTEGER,
  typed_at INTEGER,
  typed_session TEXT,
  landed_at INTEGER,
  send_now INTEGER,
  notice INTEGER,
  read_at INTEGER,
  state_at INTEGER,
  edge_ok INTEGER,
  ref TEXT,
  founder_auth INTEGER NOT NULL DEFAULT 0,
  comment_id INTEGER,
  quote TEXT,
  answers_prompt INTEGER
);
CREATE INDEX requests_target ON requests(target, state);
CREATE INDEX requests_requester_target ON requests(requester, target, id);
CREATE INDEX requests_chain ON requests(chain_id, id);
CREATE INDEX requests_parent ON requests(parent_id);
CREATE INDEX requests_touched_at ON requests(COALESCE(state_at, ts));
CREATE UNIQUE INDEX requests_ref ON requests(ref);
CREATE INDEX requests_comment ON requests(comment_id) WHERE comment_id IS NOT NULL;
CREATE INDEX requests_read_says ON requests(target, read_at) WHERE kind = 'say' AND state = 'landed';
CREATE TRIGGER requests_ref AFTER INSERT ON requests WHEN NEW.ref IS NULL
BEGIN UPDATE requests SET ref = lower(hex(randomblob(6))) WHERE id = NEW.id; END;
INSERT INTO table_changes(name) VALUES('requests');
CREATE TRIGGER tc_requests_i AFTER INSERT ON requests
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'requests'; END;
CREATE TRIGGER tc_requests_u AFTER UPDATE ON requests
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'requests'; END;
CREATE TRIGGER tc_requests_d AFTER DELETE ON requests
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'requests'; END;
