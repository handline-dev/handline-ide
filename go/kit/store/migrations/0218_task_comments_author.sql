-- additive
-- Whether a person acted after a notice to them looks for a comment of theirs since then: by author and time, not through every comment.
CREATE INDEX task_comments_author ON task_comments(author, created_at);
