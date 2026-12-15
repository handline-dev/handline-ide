-- A phone's notices are sealed for its own public key (enc_pub), kept here and never taken from the account server, which passes them on.
-- Each phone has two switches of its own, on until it turns one off: what waits for its person, and chat replies.
ALTER TABLE devices ADD COLUMN enc_pub TEXT;
ALTER TABLE devices ADD COLUMN notice_waiting INTEGER NOT NULL DEFAULT 1;
ALTER TABLE devices ADD COLUMN notice_replies INTEGER NOT NULL DEFAULT 1;
-- Only Apple's addresses are sent to: one of Google's is no address any more.
UPDATE devices SET push_platform = NULL, push_token = NULL WHERE push_platform = 'fcm';
