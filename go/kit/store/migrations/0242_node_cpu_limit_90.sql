-- A machine's CPU limit also takes 90 (nodes.cpu_limit_pct: 25, 50, 75, 90 or none). The old CHECK lists the values, and SQLite cannot change
-- one in place, so the column is moved aside, dropped with its CHECK and added again; the values are kept.
ALTER TABLE nodes ADD COLUMN cpu_limit_old INTEGER;
UPDATE nodes SET cpu_limit_old = cpu_limit_pct;
ALTER TABLE nodes DROP COLUMN cpu_limit_pct;
ALTER TABLE nodes ADD COLUMN cpu_limit_pct INTEGER CHECK (cpu_limit_pct IS NULL OR cpu_limit_pct IN (25, 50, 75, 90));
UPDATE nodes SET cpu_limit_pct = cpu_limit_old;
ALTER TABLE nodes DROP COLUMN cpu_limit_old;
