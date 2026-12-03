-- setting_changes keeps who changed a setting and when, never its value: a device's update_channel is kept by its Mac app. The device
-- rows written before were values no app read, so they go with the column.
DELETE FROM setting_changes WHERE scope = 'device';
ALTER TABLE setting_changes DROP COLUMN value;
