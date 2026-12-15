package db

// RecordSettingChange keeps who changed key at scope and target, and when.
func RecordSettingChange(q Q, scope, target, key, by string, now int64) error {
	_, err := q.Exec("INSERT INTO setting_changes(scope, target, key, changed_by, changed_at) VALUES(?, ?, ?, ?, ?) "+
		"ON CONFLICT(scope, target, key) DO UPDATE SET changed_by = excluded.changed_by, changed_at = excluded.changed_at",
		scope, target, key, by, now)
	return err
}

// ForgetSettingChanges drops who changed keys at scope and target: their values went back to following another's.
func ForgetSettingChanges(q Q, scope, target string, keys ...string) error {
	for _, key := range keys {
		if _, err := q.Exec("DELETE FROM setting_changes WHERE scope = ? AND target = ? AND key = ?", scope, target, key); err != nil {
			return err
		}
	}
	return nil
}
