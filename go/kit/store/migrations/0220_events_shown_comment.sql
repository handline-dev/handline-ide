-- additive
-- A person's view of a task asks which of a few comments a Ready or a turn put before a person: by comment, not by reading every such event.
CREATE INDEX events_shown_comment ON events(CASE WHEN json_valid(payload) THEN json_extract(payload, '$.comment') END)
  WHERE kind IN ('task_ready', 'task_turn_push', 'task_turn_ask');
