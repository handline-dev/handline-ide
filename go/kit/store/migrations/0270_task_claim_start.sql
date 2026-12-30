-- A moved claim begins only when its worktree is taken for it.
ALTER TABLE task_refs ADD COLUMN started_at INTEGER;
UPDATE task_refs SET started_at = COALESCE(copied_at, 0)
WHERE claim > 0 AND closed_at IS NULL AND (sha != '' OR reported_sha != '');
