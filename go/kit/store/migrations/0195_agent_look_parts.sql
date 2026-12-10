-- agents.look is the look itself, head/top/bottom (contract x-looks), in place of the number of a person it was; a kept number
-- becomes that person's whole look, and one past the last person none, so the daemon gives that agent one.
ALTER TABLE agents RENAME COLUMN look TO look_row;
ALTER TABLE agents ADD COLUMN look TEXT;
UPDATE agents SET look = CASE look_row
  WHEN 0 THEN 'beanie/green/charcoal'
  WHEN 1 THEN 'hood/teal/navy'
  WHEN 2 THEN 'afro/yellow/charcoal'
  WHEN 3 THEN 'bob/cream/steel'
  WHEN 4 THEN 'cap/orange/charcoal'
  WHEN 5 THEN 'pony/amber/denim'
  WHEN 6 THEN 'specs/wine/khaki'
  WHEN 7 THEN 'ginger/sky/charcoal'
  WHEN 8 THEN 'buzz/sage/tan'
  WHEN 9 THEN 'hijab/navy/grey'
  WHEN 10 THEN 'bun/blue/charcoal'
  WHEN 11 THEN 'silver/purple/charcoal'
  WHEN 12 THEN 'locs/graphite/olive'
  WHEN 13 THEN 'bucket/red/charcoal'
  WHEN 14 THEN 'flatcap/brown/brown'
  WHEN 15 THEN 'long/lilac/charcoal'
  WHEN 16 THEN 'braids/olive/charcoal'
  WHEN 17 THEN 'glasses/slate/charcoal'
END;
ALTER TABLE agents DROP COLUMN look_row;
