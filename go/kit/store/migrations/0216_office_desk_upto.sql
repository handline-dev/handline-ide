-- additive
-- office_changes.desk_upto: for a desk the daemon put in for an agent that joined, and for an undo of one, the newest agent of the team
-- then (agents.id). While no one newer joined, a desk taken back is not put in again. NULL for any other change.
ALTER TABLE office_changes ADD COLUMN desk_upto INTEGER;
