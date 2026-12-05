-- additive
-- agents.look: the row of the people sheet the agent is drawn as (go/data/team looks.go), NULL until the daemon gives it one.
ALTER TABLE agents ADD COLUMN look INTEGER;
