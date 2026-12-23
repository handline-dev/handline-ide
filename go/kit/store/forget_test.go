package store

// ForgetShared closes the handle on path, for a test that removes its home.
func ForgetShared(path string) {
	sharedMu.Lock()
	defer sharedMu.Unlock()
	if d := shared[path]; d != nil {
		d.Close()
		delete(shared, path)
	}
}
