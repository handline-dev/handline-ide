-- additive
-- task_branches: every branch a finish of a task recorded its change on (task_changes keeps only the newest), in the folder it was read
-- in, with the tip read then. A task's branches live while it is open; once it is closed the daemon removes them, local and on origin:
-- removed_tip is the local tip it removed (else origin's), so a reopen makes the branch again from it, and removed_at is set once
-- nothing of the branch is left to remove.
CREATE TABLE task_branches (
  task_id INTEGER NOT NULL,
  repo TEXT NOT NULL,
  branch TEXT NOT NULL,
  tip TEXT NOT NULL DEFAULT '',
  at INTEGER NOT NULL,
  removed_tip TEXT NOT NULL DEFAULT '',
  removed_at INTEGER,
  PRIMARY KEY (task_id, repo, branch)
);
CREATE INDEX task_branches_left ON task_branches(task_id) WHERE removed_at IS NULL;
INSERT INTO task_branches(task_id, repo, branch, tip, at) SELECT task_id, repo, branch, tip, at FROM task_changes WHERE branch != '';
