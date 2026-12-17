-- additive
-- office_layouts.aside: the arrangement the last office.reset set aside (contract OfficeLayout as JSON), which office.restore brings
-- back; aside_reset is the office's reset version before that reset, which the restore puts back so the changes made on it can be
-- undone again.
ALTER TABLE office_layouts ADD COLUMN aside TEXT;
ALTER TABLE office_layouts ADD COLUMN aside_reset INTEGER NOT NULL DEFAULT 0;
