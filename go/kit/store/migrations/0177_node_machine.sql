-- A joined machine's hardware fingerprint (nodes.machine, what device.redeem's machine names): the same machine joining again takes its
-- node and device back instead of adding another. NULL for the master's own row and a machine that named none.
ALTER TABLE nodes ADD COLUMN machine TEXT;
