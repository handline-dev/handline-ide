-- additive
-- traffic_hours: what the network doors carried each hour, counted per message and never read: by the kind of device on the other
-- end (computer, app, phone, other; all is every kind together) and the kind of traffic (screen: live screens and agents' web pages;
-- rest: everything else). hour is the hour's start in unix seconds; peak_bps is the most bytes, in and out, of one second in it.
CREATE TABLE traffic_hours (
  hour INTEGER NOT NULL,
  device TEXT NOT NULL,
  traffic TEXT NOT NULL,
  msgs_in INTEGER NOT NULL DEFAULT 0,
  msgs_out INTEGER NOT NULL DEFAULT 0,
  bytes_in INTEGER NOT NULL DEFAULT 0,
  bytes_out INTEGER NOT NULL DEFAULT 0,
  peak_bps INTEGER NOT NULL DEFAULT 0,
  PRIMARY KEY (hour, device, traffic)
) WITHOUT ROWID;
