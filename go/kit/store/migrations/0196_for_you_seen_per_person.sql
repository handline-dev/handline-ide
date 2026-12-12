-- The For you seen cursor is one per person and agent, for_you_seen:<person>:<agent>: a cursor kept for an agent alone was the first
-- owner's, the only person there was (p1 on a board that has no owner yet).
UPDATE cursors SET name = 'for_you_seen:' ||
  COALESCE((SELECT 'p' || id FROM people WHERE role = 'owner' AND removed_at IS NULL ORDER BY id LIMIT 1), 'p1') ||
  ':' || substr(name, 14)
WHERE name GLOB 'for_you_seen:*' AND substr(name, 14) NOT GLOB '*:*';
