-- additive
-- A person's turn can be dated: an ask they can act on only from a day stays off their turn until then (task_turns.from_at, the time; NULL
-- for now). A person's own put-off (prefs.nav.later) holds only for the ask it was given for, told by when it was given (at): the ones
-- kept so far are given now.
ALTER TABLE task_turns ADD COLUMN from_at INTEGER;
UPDATE prefs SET nav = json_set(nav, '$.later', (SELECT json_group_object(key, json_set(value, '$.at', strftime('%Y-%m-%dT%H:%M:%SZ', 'now')))
  FROM json_each(prefs.nav, '$.later'))) WHERE json_type(nav, '$.later') = 'object';
