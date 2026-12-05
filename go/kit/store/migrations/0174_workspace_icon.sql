-- additive
-- workspaces.icon: the name of the icon the app draws for it, from the app's own list; '' draws its letter.
-- workspaces.tint: the colour the app draws it in, 0 to 5; NULL picks one from its key.
ALTER TABLE workspaces ADD COLUMN icon TEXT NOT NULL DEFAULT '';
ALTER TABLE workspaces ADD COLUMN tint INTEGER;
