-- additive
-- device_ask_rows: the approvals a person's paired devices were asked for a new Mac joining (device.ask), one row each, for the history
-- the approval list shows. An ask is waiting until it is approved, refused, ended or expired; one still waiting when the daemon
-- stops is ended when it starts, as its Mac's connection is gone.
CREATE TABLE device_ask_rows (
	id TEXT PRIMARY KEY,
	person TEXT NOT NULL,
	name TEXT NOT NULL,
	email TEXT NOT NULL,
	state TEXT NOT NULL CHECK (state IN ('waiting', 'approved', 'refused', 'expired', 'ended')),
	at_ns INTEGER NOT NULL,
	by_name TEXT NOT NULL DEFAULT '',
	by_device TEXT NOT NULL DEFAULT ''
);
