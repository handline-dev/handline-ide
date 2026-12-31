package taskwrites

// MoveFailure is why a device move failed: Said is what the person reads after "Did not move to <device> · ", Err what the
// daemon's log keeps.
type MoveFailure struct {
	Said string
	Err  error
}

func (f *MoveFailure) Error() string { return f.Err.Error() }
func (f *MoveFailure) Unwrap() error { return f.Err }
