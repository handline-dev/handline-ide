-- An agent's transcript rows and the cursors of their writers, in the store of the person whose account runs the agent's session
-- (internal/transcript/record.go). The id is given by the writer, one count across the stores a device holds, so a row's id names it in
-- the board's view of them (it is the view's rowid, which the chat feed goes on from).
CREATE TABLE transcript_events (
  id INTEGER PRIMARY KEY,
  agent TEXT NOT NULL,
  seq INTEGER NOT NULL,
  at INTEGER NOT NULL,
  kind TEXT NOT NULL,
  item INTEGER,
  body TEXT NOT NULL,
  UNIQUE (agent, seq)
);
CREATE TABLE transcript_cursors (
  agent TEXT PRIMARY KEY,
  holder TEXT NOT NULL,
  seq INTEGER NOT NULL
);
