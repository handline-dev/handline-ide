-- Background work runs on one clock, bg_grace_s, from one notice: the agent settings for a separate notice delay and a periodic check go.
ALTER TABLE agents DROP COLUMN bg_notice_s;
ALTER TABLE agents DROP COLUMN bg_check_s;
