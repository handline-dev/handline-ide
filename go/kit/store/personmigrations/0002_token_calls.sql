-- What each API call spent, per account (accounts/usage/tokenlog.go): one row per response, keyed by (session, req). The id is given by
-- the writer, one count across the stores a device holds, so a row's id names it in the board's view of them (it is the view's rowid).
CREATE TABLE token_calls (
  id INTEGER PRIMARY KEY,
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
  reported_usd REAL,
  UNIQUE (session, req)
);
CREATE INDEX token_calls_account_ts ON token_calls(account, ts);
CREATE INDEX token_calls_ts ON token_calls(ts);
CREATE INDEX token_calls_task ON token_calls(task_id) WHERE task_id IS NOT NULL;
CREATE INDEX token_calls_agent_ts ON token_calls(agent, ts) WHERE agent <> '';
