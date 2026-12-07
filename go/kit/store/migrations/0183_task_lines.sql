-- additive
-- task_lines: a task's numbered done lines, one row per number ever given; a dropped line keeps its row with no text, so its number is
-- not given again. at is when the line was last written.
CREATE TABLE task_lines (
  task_id INTEGER NOT NULL REFERENCES tasks(id),
  n INTEGER NOT NULL,
  text TEXT,
  at INTEGER NOT NULL,
  PRIMARY KEY (task_id, n)
) WITHOUT ROWID;
-- task_covers: the lines of line_task a sub-task carries; only the row whose line_task is the sub-task's parent now counts.
CREATE TABLE task_covers (
  task_id INTEGER NOT NULL REFERENCES tasks(id),
  line_task INTEGER NOT NULL,
  n INTEGER NOT NULL,
  PRIMARY KEY (task_id, line_task, n)
) WITHOUT ROWID;
CREATE INDEX task_covers_line ON task_covers(line_task, n);
