-- additive
-- task_comments.revises: the earlier comment of the same author on the same task that this one is the new version of; a comment is revised
-- at most once, so its revisions form one chain.
ALTER TABLE task_comments ADD COLUMN revises INTEGER;
CREATE UNIQUE INDEX task_comments_revises ON task_comments(revises) WHERE revises IS NOT NULL;
