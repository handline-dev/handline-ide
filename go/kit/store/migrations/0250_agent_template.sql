-- additive
-- agents.template and agents.job: the team template an agent was hired from and its job in it, as keys of the shipped catalogue.
-- NULL for an agent made by hand. No text is copied: what the agent could run is read from the catalogue.
ALTER TABLE agents ADD COLUMN template TEXT;
ALTER TABLE agents ADD COLUMN job TEXT;
