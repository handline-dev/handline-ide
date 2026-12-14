-- additive
-- people.look: what the person is drawn as in the Town, in the text form of an agent's look (go/data/team looks.go Look.Text); NULL
-- until they pick one (person.set_look).
ALTER TABLE people ADD COLUMN look TEXT;
