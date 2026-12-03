-- A token call is one API response, keyed by (session, req): an account move copies the conversation into the new account's folder,
-- and reading the copy must not file each response again. Of a response filed twice, the row with a task stays, else the first.
DELETE FROM token_calls WHERE rowid IN (SELECT rowid FROM (SELECT rowid, ROW_NUMBER() OVER (PARTITION BY session, req
  ORDER BY task_id IS NULL, rowid) AS n FROM token_calls) WHERE n > 1);

CREATE TABLE token_calls_new (
  account TEXT NOT NULL,
  session TEXT NOT NULL,
  req TEXT NOT NULL,
  ts INTEGER NOT NULL,
  model TEXT NOT NULL,
  cwd TEXT NOT NULL,
  side INTEGER NOT NULL DEFAULT 0,
  inp INTEGER NOT NULL,
  cc INTEGER NOT NULL,
  cr INTEGER NOT NULL,
  out INTEGER NOT NULL,
  thinking INTEGER NOT NULL,
  cc1h INTEGER NOT NULL DEFAULT 0,
  agent TEXT NOT NULL DEFAULT '',
  task_id INTEGER,
  node TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (session, req)
);
INSERT INTO token_calls_new(rowid, account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, cc1h, agent, task_id, node)
  SELECT rowid, account, session, req, ts, model, cwd, side, inp, cc, cr, out, thinking, cc1h, agent, task_id, node FROM token_calls;
DROP TABLE token_calls;
ALTER TABLE token_calls_new RENAME TO token_calls;
CREATE INDEX token_calls_account_ts ON token_calls(account, ts);
CREATE INDEX token_calls_ts ON token_calls(ts);
CREATE INDEX token_calls_task ON token_calls(task_id) WHERE task_id IS NOT NULL;
CREATE INDEX token_calls_agent_ts ON token_calls(agent, ts) WHERE agent <> '';
