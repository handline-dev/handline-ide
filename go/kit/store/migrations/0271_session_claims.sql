ALTER TABLE node_sessions ADD COLUMN session TEXT NOT NULL DEFAULT '';

CREATE TABLE session_claims (
    session TEXT PRIMARY KEY,
    node TEXT NOT NULL,
    agent TEXT NOT NULL,
    task INTEGER NOT NULL,
    claim INTEGER NOT NULL
);
