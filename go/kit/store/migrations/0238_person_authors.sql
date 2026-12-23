-- additive
-- The author a person's seats commit as: the typed one, else the default of their sign-in, as their own device last told the
-- main computer. One row per person; the last told wins.
CREATE TABLE person_authors (
    person TEXT PRIMARY KEY,
    name TEXT NOT NULL,
    email TEXT NOT NULL,
    updated_at INTEGER NOT NULL
);
