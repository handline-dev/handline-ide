-- The queue of unsent messages, which nothing fills, and the columns nothing writes or nothing reads.
DROP TABLE pending_messages;
ALTER TABLE requests DROP COLUMN relation;
ALTER TABLE requests DROP COLUMN response;
ALTER TABLE requests DROP COLUMN moot_by;
ALTER TABLE requests DROP COLUMN files;
ALTER TABLE tasks DROP COLUMN done_via;
ALTER TABLE tasks DROP COLUMN closed_by;
ALTER TABLE prompt_blocks DROP COLUMN wait_id;
ALTER TABLE prompt_blocks DROP COLUMN answer_said;
ALTER TABLE transcript_events DROP COLUMN turn;
ALTER TABLE transcript_events DROP COLUMN session;
ALTER TABLE stream_log DROP COLUMN actor;
ALTER TABLE usage_samples DROP COLUMN exists_;
ALTER TABLE usage_samples DROP COLUMN error;
