package placement

// HoldVendor keeps new sessions of vendor from starting on node, for cause (its CLI is being updated there), until the returned release
// is called. Sessions already open are not touched.
func (p *Placer) HoldVendor(node, vendor, cause string) (release func()) {
	key := node + "\x00" + vendor
	p.mu.Lock()
	if p.updating == nil {
		p.updating = map[string]string{}
	}
	p.updating[key] = cause
	p.mu.Unlock()
	return func() {
		p.mu.Lock()
		delete(p.updating, key)
		p.mu.Unlock()
	}
}
