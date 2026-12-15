-- A helper's vendor, model and effort set on its row are its own from now on. A seat made before copied its agent's then and has run its
-- agent's since: those copies go, so it follows its agent until a person sets one on the helper. A person's seat always follows its agent.
UPDATE agents SET vendor = NULL, model = NULL, effort = NULL WHERE hired_from IS NOT NULL;
