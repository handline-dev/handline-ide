-- put_back keeps what was entered on this board from a board set aside when a newer master outranked its master: the set-aside board
-- (its node and file name), the kind and id of the item there, and the row it became here. The set-aside board's listing leaves these
-- out, and a comment put back later goes under the task its own task became.
CREATE TABLE put_back (
  board TEXT NOT NULL,
  kind TEXT NOT NULL,
  aside_id INTEGER NOT NULL,
  new_id INTEGER NOT NULL,
  at INTEGER NOT NULL,
  PRIMARY KEY (board, kind, aside_id)
) WITHOUT ROWID;
