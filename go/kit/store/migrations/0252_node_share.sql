-- Share this Mac replaces lend: nodes.share is whether a machine takes other people's work (off, team: the whole team, people: only those in
-- share_with, a JSON list of person keys), set by its own person. NULL follows its person: team on the owner's machine, off on another person's.
-- A machine that set lend kept its meaning: always or idle shares with the team, never does not.
ALTER TABLE nodes ADD COLUMN share TEXT CHECK (share IS NULL OR share IN ('off', 'team', 'people'));
ALTER TABLE nodes ADD COLUMN share_with TEXT;
UPDATE nodes SET share = CASE lend WHEN 'never' THEN 'off' ELSE 'team' END WHERE lend IS NOT NULL;
ALTER TABLE nodes DROP COLUMN lend;
