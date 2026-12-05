-- additive
-- comment_tells is counted: which requests forward a comment decides which chat tabs draw them, so the chat watcher names it.
INSERT INTO table_changes(name) VALUES('comment_tells');
CREATE TRIGGER tc_comment_tells_i AFTER INSERT ON comment_tells
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'comment_tells'; END;
CREATE TRIGGER tc_comment_tells_u AFTER UPDATE ON comment_tells
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'comment_tells'; END;
CREATE TRIGGER tc_comment_tells_d AFTER DELETE ON comment_tells
BEGIN UPDATE table_changes SET n = n + 1 WHERE name = 'comment_tells'; END;
