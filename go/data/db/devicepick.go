package db

import (
	"database/sql"
	"errors"
)

// TaskDeviceAuto is whether a person set the task to Automatic, so that its agent's pick does not place it.
func TaskDeviceAuto(q Q, task int64) (bool, error) {
	var auto bool
	err := q.QueryRow("SELECT device_auto FROM tasks WHERE id = ?", task).Scan(&auto)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return auto, err
}

// SetTaskDeviceAuto takes away a person's choice of the task's machine and keeps Automatic as the choice. The machine the task is on
// stays.
func SetTaskDeviceAuto(q Q, task int64) error {
	_, err := q.Exec("UPDATE tasks SET device_by = NULL, device_auto = 1 WHERE id = ?", task)
	return err
}

// KeepTaskDeviceBy records person's choice of the machine a task is already on, or is to start on.
func KeepTaskDeviceBy(q Q, task int64, node, person string) error {
	_, err := q.Exec("UPDATE tasks SET device = NULLIF(?, ''), device_by = NULLIF(?, ''), device_auto = 0 WHERE id = ?", node, person, task)
	return err
}

// ClearTaskChooser says no person chose the machine the task is on.
func ClearTaskChooser(q Q, task int64) error {
	_, err := q.Exec("UPDATE tasks SET device_by = NULL WHERE id = ?", task)
	return err
}
