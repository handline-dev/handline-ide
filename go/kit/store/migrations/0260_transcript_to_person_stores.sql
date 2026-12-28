-- An agent's transcript rows live in the store of the person whose account runs its session (person.go): the rows are copied there by
-- the step's Go part, then the board's table goes. Rows of an agent with no owner left on the board stay behind.
DROP TABLE transcript_events;
