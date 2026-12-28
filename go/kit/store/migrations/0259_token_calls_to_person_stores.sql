-- The token log lives in each account owner's own store (person.go): the rows are copied there by the step's Go part, then the board's
-- table goes. The board keeps no token log.
DROP TABLE token_calls;
