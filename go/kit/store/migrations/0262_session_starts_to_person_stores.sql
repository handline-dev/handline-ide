-- The starts of an agent's sessions live in the store of the person whose account runs it (person.go), which counts their changes itself:
-- the rows are copied there by the step's Go part, then the board's table and its count go. A start of an agent no one owns (no account owner, no agent owner) has no store to go to and goes with the table.
DROP TABLE session_starts;
DELETE FROM table_changes WHERE name = 'session_starts';
