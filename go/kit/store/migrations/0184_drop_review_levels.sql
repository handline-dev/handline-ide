-- Review levels are gone: every finish due for review is Ready for the founder. Their rows, who changed them, the step-down offers'
-- answers and dismissals go with them.
DROP TRIGGER tc_review_levels_i;
DROP TRIGGER tc_review_levels_u;
DROP TRIGGER tc_review_levels_d;
DELETE FROM table_changes WHERE name = 'review_levels';
DROP INDEX review_levels_agent;
DROP TABLE review_levels;
DELETE FROM setting_changes WHERE key LIKE 'review.%';
DELETE FROM events WHERE kind = 'warning_answer' AND json_valid(payload) AND json_extract(payload, '$.warning') LIKE 'review:%';
DELETE FROM meta WHERE name LIKE 'warning\_dismissed:review:%' ESCAPE '\';
