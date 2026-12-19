-- additive
-- The open tasks and the tasks sent are a few of every task ever made: each read of them seeks these instead of reading the whole table.
CREATE INDEX tasks_open ON tasks(id) WHERE done_evidence IS NULL AND discarded_by IS NULL;
CREATE INDEX tasks_sent ON tasks(id) WHERE sent_at IS NOT NULL;
