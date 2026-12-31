-- One task's events, whatever their kind. events_kind_task needs a kind first, so a read that names none scanned every event.
CREATE INDEX events_task ON events(CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END)
    WHERE CASE WHEN json_valid(payload) THEN json_extract(payload, '$.task_id') END IS NOT NULL;
