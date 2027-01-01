package db

import "database/sql"

// RegistrationRemoval is a device's registration at the account server that is still to be removed there.
type RegistrationRemoval struct {
	AccountDevice, Device string
	RetryAt               int64
}

// AddRegistrationRemoval keeps that the registration accountDevice of device is to be removed at the account server, to be tried now.
func AddRegistrationRemoval(q Q, accountDevice, device string, now int64) error {
	_, err := q.Exec("INSERT INTO registration_removals(account_device, device, created_at) VALUES(?, ?, ?) ON CONFLICT(account_device) DO NOTHING",
		accountDevice, device, now)
	return err
}

// RegistrationRemovals is every registration still to be removed, the oldest first.
func RegistrationRemovals(q Q) ([]RegistrationRemoval, error) {
	return Collect[RegistrationRemoval](q.Query("SELECT account_device, device, retry_at FROM registration_removals ORDER BY created_at, account_device"))(
		func(rows *sql.Rows) (RegistrationRemoval, error) {
			var r RegistrationRemoval
			return r, rows.Scan(&r.AccountDevice, &r.Device, &r.RetryAt)
		})
}

// RetryRegistrationRemoval keeps why the account server did not take the removal and when to ask again.
func RetryRegistrationRemoval(q Q, accountDevice, reason string, retryAt int64) error {
	_, err := q.Exec("UPDATE registration_removals SET reason = ?, retry_at = ? WHERE account_device = ?", reason, retryAt, accountDevice)
	return err
}

// RegistrationRemoved ends the removal of accountDevice: the account server has taken it.
func RegistrationRemoved(q Q, accountDevice string) error {
	_, err := q.Exec("DELETE FROM registration_removals WHERE account_device = ?", accountDevice)
	return err
}
