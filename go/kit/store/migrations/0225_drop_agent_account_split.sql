-- account_split is each person's own (people.account_split), so an agent's own value goes.
ALTER TABLE agents DROP COLUMN account_split;
