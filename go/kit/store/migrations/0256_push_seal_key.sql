-- The hybrid post-quantum public key (X-Wing, base64url) a phone's notices are sealed for; empty while the phone still takes the older
-- seal for its X25519 key.
ALTER TABLE devices ADD COLUMN push_seal_pub TEXT NOT NULL DEFAULT '';
