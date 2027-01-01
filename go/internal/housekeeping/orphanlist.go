package housekeeping

// ListOnly is an Orphans.End that ends nothing: it reports each tree once, for the first run of the rule, whose list is read before
// anything is ended.
func ListOnly(report func(Thing) error) func(Thing) error {
	type top struct {
		pid   int
		start int64
	}
	told := map[top]bool{}
	return func(t Thing) error {
		k := top{t.Procs[0].PID, t.Procs[0].Start}
		if told[k] {
			return nil
		}
		if err := report(t); err != nil {
			return err
		}
		told[k] = true
		return nil
	}
}
