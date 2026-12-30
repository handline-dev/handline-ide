ALTER TABLE tasks ADD COLUMN own_part TEXT CHECK (own_part IN ('open', 'done'));
