-- One stop record per agent, on agent_state: why it is not running (stop_kind), since when, how many tries have failed, when the next is
-- due, and the facts the card shows. It replaces stall_kind and stall_args and the failure streak (failures). A stalled row carries over:
-- its kind (a stall with none was a handoff or turn that failed), its time, its streak and its facts. A streak short of a stall was only a
-- count and is not a stop.
ALTER TABLE agent_state ADD COLUMN stop_kind TEXT;
ALTER TABLE agent_state ADD COLUMN stop_since INTEGER;
ALTER TABLE agent_state ADD COLUMN stop_tries INTEGER NOT NULL DEFAULT 0;
ALTER TABLE agent_state ADD COLUMN stop_retry_at INTEGER;
ALTER TABLE agent_state ADD COLUMN stop_facts TEXT;
UPDATE agent_state SET stop_kind = COALESCE(NULLIF(stall_kind, ''), 'handoff'), stop_since = updated, stop_tries = CASE WHEN stall_kind IN ('trust', 'dialog', 'login') THEN failures ELSE MAX(failures, 3) END,
  stop_facts = stall_args WHERE state = 'STALLED';
ALTER TABLE agent_state DROP COLUMN stall_kind;
ALTER TABLE agent_state DROP COLUMN stall_args;
ALTER TABLE agent_state DROP COLUMN failures;
