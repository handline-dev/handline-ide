-- additive
-- What token_calls held, kept after its rows are deleted (PruneTokenCalls): one row per UTC day (day is the unix second it starts),
-- account, agent, task (0 for none) and model. reported_usd is NULL when no call of the row reported one.
CREATE TABLE token_days (
  day INTEGER NOT NULL,
  account TEXT NOT NULL,
  agent TEXT NOT NULL,
  task_id INTEGER NOT NULL,
  model TEXT NOT NULL,
  calls INTEGER NOT NULL,
  inp INTEGER NOT NULL,
  cc INTEGER NOT NULL,
  cr INTEGER NOT NULL,
  out INTEGER NOT NULL,
  thinking INTEGER NOT NULL,
  cc1h INTEGER NOT NULL,
  reported_usd REAL,
  PRIMARY KEY (day, account, agent, task_id, model)
) WITHOUT ROWID;
-- The calls already added to token_days, by a hash of (session, req): a transcript read again later files none of them a second time.
CREATE TABLE token_summed (key INTEGER PRIMARY KEY);
-- What each session's summed calls reported in dollars: a session reports its total so far, and a call is filed with what is new.
CREATE TABLE token_summed_usd (session TEXT PRIMARY KEY, reported_usd REAL NOT NULL) WITHOUT ROWID;
