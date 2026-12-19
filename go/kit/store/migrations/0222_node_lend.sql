-- additive
-- nodes.lend: when the machine takes heavy runs from the main machine (the lend setting, set by its own person): idle, always or never.
-- NULL follows its person: idle for the owner's machine, never for another person's.
ALTER TABLE nodes ADD COLUMN lend TEXT CHECK (lend IS NULL OR lend IN ('idle', 'always', 'never'));
