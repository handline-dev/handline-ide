-- nodes.name kept a machine's name beside its device's; a machine has one name, its device's (devices.name), which its owner can change.
ALTER TABLE nodes DROP COLUMN name;
