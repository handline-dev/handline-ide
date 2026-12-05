-- additive
-- The founder's mailbox (reads.mailboxRowsKept) read every request ever sent to them for each look: these two partial indexes hold only
-- what it lists. The first's WHERE is db.FounderOpen("") word for word, which is what lets a query that says it use it.
CREATE INDEX requests_founder_open ON requests(target, id)
  WHERE (state = 'queued' OR (kind = 'say' AND state = 'landed' AND landed_at IS NOT NULL AND read_at IS NULL));
CREATE INDEX requests_read_says ON requests(target, read_at) WHERE kind = 'say' AND state = 'landed';
