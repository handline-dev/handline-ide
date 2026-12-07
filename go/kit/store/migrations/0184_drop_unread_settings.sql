-- Settings and a counter nothing reads: an agent's weight, its peer_inbox switch, the idle cache renewal and idle fold switches, and
-- the continuations count of agent_state.
ALTER TABLE agents DROP COLUMN weight;
ALTER TABLE agents DROP COLUMN peer_inbox;
ALTER TABLE agents DROP COLUMN cache_renewal;
ALTER TABLE agents DROP COLUMN idle_fold;
ALTER TABLE agents DROP COLUMN idle_fold_tokens;
ALTER TABLE agents DROP COLUMN idle_fold_after_s;
ALTER TABLE agent_state DROP COLUMN continuations;
