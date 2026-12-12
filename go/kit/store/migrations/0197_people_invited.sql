-- additive
-- people.invite_expires_at: set while the person is invited and has not joined (person.invite): their row has no name yet, and their
-- invite link works until then. NULL once they joined with their name (person.join), and for everyone added before.
ALTER TABLE people ADD COLUMN invite_expires_at INTEGER;
