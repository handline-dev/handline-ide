-- A machine's CPU limit (nodes.cpu_limit_pct, set by its person with device.set): no new session starts on it while every process on it
-- uses that share of the whole machine or more; on the master's own row it is where new sessions start to go to other machines. NULL is
-- no limit. It replaces the cap on a machine's agents' memory in GB.
ALTER TABLE nodes ADD COLUMN cpu_limit_pct INTEGER CHECK (cpu_limit_pct IS NULL OR cpu_limit_pct IN (25, 50, 75));
ALTER TABLE nodes DROP COLUMN memory_max_gb;
