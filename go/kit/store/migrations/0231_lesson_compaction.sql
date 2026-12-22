-- additive
CREATE TABLE lesson_fold_passes (
  agent TEXT PRIMARY KEY,
  lessons TEXT NOT NULL,
  checked_at INTEGER NOT NULL
);

CREATE TABLE rule_compaction_reviews (
  person TEXT PRIMARY KEY,
  id TEXT NOT NULL UNIQUE,
  plan TEXT NOT NULL,
  created_at INTEGER NOT NULL,
  applied INTEGER NOT NULL DEFAULT 0
);
