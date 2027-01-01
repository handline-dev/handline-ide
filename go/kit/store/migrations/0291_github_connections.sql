-- additive
-- One state for each person's GitHub connection on each machine; credentials remain on that machine.
CREATE TABLE github_connections (
    person TEXT NOT NULL,
    node TEXT NOT NULL,
    state TEXT NOT NULL CHECK (state IN ('not_connected', 'connected', 'refused', 'disconnecting')),
    conn TEXT NOT NULL DEFAULT '',
    gh_id INTEGER NOT NULL DEFAULT 0,
    login TEXT NOT NULL DEFAULT '',
    name TEXT NOT NULL DEFAULT '',
    attempt TEXT NOT NULL DEFAULT '',
    attempt_at INTEGER NOT NULL DEFAULT 0,
    last INTEGER NOT NULL DEFAULT 0,
    since INTEGER NOT NULL DEFAULT 0,
    PRIMARY KEY (person, node)
);

INSERT INTO table_changes(name) VALUES('github_connections');
CREATE TRIGGER tc_github_connections_i AFTER INSERT ON github_connections
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'github_connections'; END;
CREATE TRIGGER tc_github_connections_u AFTER UPDATE ON github_connections
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'github_connections'; END;
CREATE TRIGGER tc_github_connections_d AFTER DELETE ON github_connections
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'github_connections'; END;
