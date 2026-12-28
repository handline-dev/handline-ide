-- A person's own store: what they alone read. The account usage log comes first; the ids are given by the writer (one count across the
-- stores a device holds, so a reader that goes on from the last id it saw misses nothing).
CREATE TABLE usage_samples (
  id INTEGER PRIMARY KEY,
  account TEXT NOT NULL,
  ts INTEGER NOT NULL,
  collected_at INTEGER,
  windows TEXT,
  logged_out INTEGER NOT NULL DEFAULT 0,
  extra TEXT
);
CREATE INDEX usage_samples_account_ts ON usage_samples(account, ts);
CREATE INDEX usage_samples_ts ON usage_samples(ts);
