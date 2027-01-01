-- additive
-- registration_removals: a device's registration at the account server that this main computer still has to remove, so its key buys no
-- relay token. A row is a removal under way (removing); it is deleted when the account server has taken it. reason says why the last try
-- failed; retry_at is when it is tried again.
CREATE TABLE registration_removals (
	account_device TEXT PRIMARY KEY,
	device TEXT NOT NULL,
	created_at INTEGER NOT NULL,
	reason TEXT,
	retry_at INTEGER NOT NULL DEFAULT 0
);
