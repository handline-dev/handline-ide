-- additive
-- nodes.door_signer: the fingerprint of the ML-DSA-65 key the machine's door signs its connections with, kept beside door_fp the same
-- way, so a runner that adopts the machine as master pins the key as well as the certificate.
ALTER TABLE nodes ADD COLUMN door_signer TEXT;
