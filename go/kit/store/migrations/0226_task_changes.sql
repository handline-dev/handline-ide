-- additive
-- task_changes: each task's change as the daemon read it at its newest finish that found commits (a handoff to the land_by agent, a
-- done): the folder it was read in, the branch, the base and tip, and the patch-id of base..tip (content). Its commits are
-- task_change_commits, kept by their author date and email too, which git keeps when a rebase, an amend or a conflict fix gives a
-- commit a new sha: that is how a commit found later is told to be the task's.
CREATE TABLE task_changes (
  task_id INTEGER PRIMARY KEY,
  repo TEXT NOT NULL,
  branch TEXT NOT NULL DEFAULT '',
  base TEXT NOT NULL DEFAULT '',
  tip TEXT NOT NULL DEFAULT '',
  content TEXT NOT NULL DEFAULT '',
  at INTEGER NOT NULL
);
CREATE TABLE task_change_commits (
  task_id INTEGER NOT NULL,
  sha TEXT NOT NULL,
  author_date INTEGER NOT NULL,
  author_email TEXT NOT NULL,
  subject TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (task_id, sha)
);
CREATE INDEX task_change_commits_author ON task_change_commits(author_date, author_email);
