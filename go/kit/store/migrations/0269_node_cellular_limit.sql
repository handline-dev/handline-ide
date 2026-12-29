-- Whether the limit on cellular data holds on a machine (nodes.cellular_limit, set by its person with setting.set): on, the board's
-- copy, the commits of tasks and heavy runs wait while its network is cellular data or in Low Data Mode.
ALTER TABLE nodes ADD COLUMN cellular_limit INTEGER NOT NULL DEFAULT 1 CHECK (cellular_limit IN (0, 1));
