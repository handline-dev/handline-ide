package sessionstate

import "github.com/handline/handline/go/data/db"

// data/team sets the writer in the daemon; it lies above this package, so these tests write the columns they change themselves.
func init() {
	WriteModelValue = func(q db.Q, id int64, column string, value *string) (err error) {
		switch column {
		case "model":
			_, err = q.Exec("UPDATE agents SET model=? WHERE id=?", value, id)
		case "vendor":
			_, err = q.Exec("UPDATE agents SET vendor=? WHERE id=?", value, id)
		default:
			_, err = q.Exec("UPDATE agents SET account=? WHERE id=?", value, id)
		}
		return err
	}
}
