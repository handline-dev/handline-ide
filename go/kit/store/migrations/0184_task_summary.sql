-- tasks.summary: one line of what the task changes for the founder, in the language they write in; NULL for none. Its versions are
-- its edit_task events.
ALTER TABLE tasks ADD COLUMN summary TEXT;
