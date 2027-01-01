package turns

// Job is one running background task from a Stop.
type Job struct{ ID, Name, Type, Command string }

// runningTasks are the entries of Stop's background_tasks still running.
func runningTasks(v any) []Job {
	list, _ := v.([]any)
	var out []Job
	for _, e := range list {
		m, _ := e.(map[string]any)
		if m == nil || m["status"] != "running" {
			continue
		}
		d, _ := m["description"].(string)
		cmd := ""
		if d == "" {
			d, _ = m["command"].(string)
			cmd = d
		}
		typ, _ := m["type"].(string)
		if typ != "" {
			d = typ + ": " + d
		}
		id, _ := m["id"].(string)
		out = append(out, Job{ID: id, Name: d, Type: typ, Command: cmd})
	}
	return out
}
