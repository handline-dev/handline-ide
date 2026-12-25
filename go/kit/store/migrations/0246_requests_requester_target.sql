-- additive
-- The newest message one agent sent another: the rules fold looks it up for each message a person typed, and by requester alone each lookup
-- walked and sorted all that agent ever sent. A read that long keeps the WAL from being checkpointed, which slows every other read.
CREATE INDEX requests_requester_target ON requests(requester, target, id);
