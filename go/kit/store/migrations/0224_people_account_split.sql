-- additive
-- people.account_split: whether the daemon places and moves the agents that run on the person's accounts by their room (auto) or keeps
-- each on the account it is on (manual), set by that person alone. NULL is manual, and the person is asked once they have two accounts.
-- Every person here before it keeps auto, the way their agents ran until now.
ALTER TABLE people ADD COLUMN account_split TEXT CHECK (account_split IS NULL OR account_split IN ('auto', 'manual'));
UPDATE people SET account_split = 'auto';
