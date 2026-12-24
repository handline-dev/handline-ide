-- additive
-- The repository an agent's last git push was refused for on its machine, because GitHub is not connected there or does not allow it.
-- One row per agent, kept until a push there is accepted or its person connects GitHub on that machine.
CREATE TABLE agent_github_refusals (
    agent TEXT PRIMARY KEY,
    node TEXT NOT NULL,
    repo TEXT NOT NULL,
    at INTEGER NOT NULL
);
