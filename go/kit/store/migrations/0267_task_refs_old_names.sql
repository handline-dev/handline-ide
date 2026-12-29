-- Claims made before the copy record keep their pinned sha, but their ref carried a random name under another prefix. Give them the claim
-- ref name the main computer now keeps, so the readers of the record see one kind of name; a claim with no folder is not held here yet.
UPDATE task_refs SET ref = 'refs/handline/work/' || task || '-' || claim WHERE ref NOT LIKE 'refs/handline/work/%';
