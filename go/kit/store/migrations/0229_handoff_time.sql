-- additive
CREATE INDEX events_handoff_from_ts ON events(json_extract(payload, '$.from'), ts)
  WHERE kind = 'task_handoff' AND json_valid(payload);
