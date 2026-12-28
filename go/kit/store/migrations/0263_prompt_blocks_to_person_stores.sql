-- The questions an agent asks a person live in the store of the person whose account runs it (person.go), which counts their changes
-- itself: the rows are copied there by the step's Go part, then the board's table and its count go. A question of an agent no one owns
-- has no store to go to and goes with the table.
DROP TABLE prompt_blocks;
DELETE FROM table_changes WHERE name = 'prompt_blocks';
