-- A task's commits are copied to the main computer over the machines' own links and kept there under a local ref of the claim, never
-- pushed. task_refs becomes the record of that copy: the sha the main computer holds per claim and when it took it, the folder it keeps
-- them in, and what the machine the claim runs on last said it has, which the main computer pulls (workcopy).
ALTER TABLE task_refs RENAME COLUMN pushed_at TO copied_at;
ALTER TABLE task_refs ADD COLUMN folder TEXT NOT NULL DEFAULT '';
ALTER TABLE task_refs ADD COLUMN reported_sha TEXT NOT NULL DEFAULT '';
ALTER TABLE task_refs ADD COLUMN reported_node TEXT NOT NULL DEFAULT '';
ALTER TABLE task_refs ADD COLUMN reported_agent TEXT NOT NULL DEFAULT '';
ALTER TABLE task_refs ADD COLUMN reported_folder TEXT NOT NULL DEFAULT '';
ALTER TABLE task_refs ADD COLUMN removed_at INTEGER;
