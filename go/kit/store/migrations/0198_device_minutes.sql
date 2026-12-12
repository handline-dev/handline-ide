-- additive
-- device_minutes is each device's whole-machine CPU per minute, written by the master: the average and peak in percent of the whole
-- machine, its cores, and whether it was On (nodes.working). The master's own row comes from its samples, a runner's from its
-- heartbeats; a minute the device was offline or asleep has no row. Kept as long as load_minutes.
CREATE TABLE device_minutes (
  minute INTEGER NOT NULL,
  node TEXT NOT NULL,
  cpu_avg REAL NOT NULL,
  cpu_max REAL NOT NULL,
  cores INTEGER NOT NULL,
  working INTEGER NOT NULL CHECK (working IN (0, 1)),
  PRIMARY KEY (minute, node)
) WITHOUT ROWID;
