-- additive
-- task_comments.page: the agent whose browser page the comment puts before the person it asks (task.comment.add page); a hold of that
-- page that ends gives the turn back.
ALTER TABLE task_comments ADD COLUMN page TEXT;
