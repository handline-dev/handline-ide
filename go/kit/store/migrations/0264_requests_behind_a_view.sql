-- The board's requests table is renamed so the name `requests` can be a view over it and over the requests each person's store holds
-- (person.go): a reader of requests keeps its SQL. Its indexes and triggers follow the rename; its count (table_changes) keeps its name,
-- and each store counts its own under the same one.
ALTER TABLE requests RENAME TO board_requests;
