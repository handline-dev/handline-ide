-- These agent settings are fixed or gone, the same for every agent.
ALTER TABLE agents DROP COLUMN handoff_note;
ALTER TABLE agents DROP COLUMN no_silence_reminder;
ALTER TABLE agents DROP COLUMN lean_prompt;
ALTER TABLE agents DROP COLUMN screen_fix_known_folders;
ALTER TABLE agents DROP COLUMN handoff_prompt;
ALTER TABLE agents DROP COLUMN park_timeout_s;
ALTER TABLE agents DROP COLUMN bg_grace_s;
ALTER TABLE agents DROP COLUMN notice_digest_s;
ALTER TABLE agents DROP COLUMN screen_give_back_s;
ALTER TABLE agents DROP COLUMN screen_fix_lines;
ALTER TABLE agents DROP COLUMN compact_now_stops_turn;
ALTER TABLE agents DROP COLUMN ignore_cache_expiry;
ALTER TABLE agents DROP COLUMN move_background_wait_s;
