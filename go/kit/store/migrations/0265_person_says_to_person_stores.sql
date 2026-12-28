-- A say between a person and an agent lives in the store of the person (person.go), which counts its changes itself: the rows are copied
-- there by the step's Go part, then they leave the board's table. Every request takes its id from this one count, advanced in a write to
-- the board, so a say written to a store and a request written to the board never take the same id.
CREATE TABLE request_counter (last INTEGER NOT NULL);
INSERT INTO request_counter(last) VALUES(0);
DELETE FROM board_requests WHERE kind = 'say' AND ((requester GLOB 'p[0-9]*' AND target GLOB 'a[0-9]*') OR (target GLOB 'p[0-9]*' AND requester GLOB 'a[0-9]*'));
