package accountsrv

// Stored is a client of server for a home's stored sign-ins: what the server says of such a key (refused, suspended, taken) is a step
// of that sign-in, so no caller decides it. changed, when set, is called when a sign-in moved; it must not block.
func Stored(home, server string, changed func()) *Client {
	c := New(server)
	c.heard = func(key string, answer error) error {
		moved, err := hear(home, key, answer)
		if moved && changed != nil {
			changed()
		}
		return err
	}
	return c
}

func hear(home, key string, answer error) (bool, error) {
	ev := accepted
	switch {
	case answer == nil:
	case Is(answer, "unauthorized"):
		ev = unauthorized
	case Is(answer, "suspended"):
		ev = suspension
	default:
		return false, nil
	}
	for _, name := range []string{grantName, appKeyName} {
		r := read(home, name)
		if r.Key != key {
			continue
		}
		if to, known := table[r.phase()][ev]; !known || to == r.phase() { // most calls change nothing: no lock for those
			break
		}
		return step(home, name, ev, func(now record) bool { return now.Key == key }, nil)
	}
	return false, nil
}
