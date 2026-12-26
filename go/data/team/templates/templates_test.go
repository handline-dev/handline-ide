package templates

import (
	"strings"
	"testing"
	"testing/fstest"
)

// base is a catalogue that loads, for a test to break one thing in.
func base() fstest.MapFS {
	return fstest.MapFS{
		"tags.yaml":    {Data: []byte("make: {web: Web}\nwork: {builds: Builds}\nsize: {solo: Solo}\n")},
		"plans.yaml":   {Data: []byte("rule: {tasks_per_agent_week: 20, task_cost_usd: {large: 3, small: 1}, base_week_usd: 200, base_five_hours_usd: 20, fit: 0.75, windows_per_day: 2, working_days: 5}\nplans:\n  - {vendor: claude, key: pro, name: Pro, usd_month: 20, week_multiple: 1, five_hours_multiple: 1, source: https://x, checked: 2026-12-26}\n")},
		"jobs/lead.md": {Data: []byte("---\nkey: lead\ntitle: Lead\ndoes: d\nwork_from: person\nsize: large\ntags: [builds]\n---\nrole\n")},
		"teams/one.md": {Data: []byte("---\nkey: one\ntitle: One\nline: l\ntags: [web]\nagents:\n  - job: lead\n---\n")},
	}
}

// stubCron reads five fields as a daily run.
func stubCron(expr string) (float64, bool) { return 7, len(strings.Fields(expr)) == 5 }

func TestTheCatalogueRefusesWhatIsWrong(t *testing.T) {
	if _, err := Load(base(), stubCron); err != nil {
		t.Fatal(err)
	}
	three := "tags: [builds]\nschedules:\n  - {cron: '0 9 * * *', message: m}\n  - {cron: '0 10 * * *', message: m}\n  - {cron: '0 11 * * *', message: m}"
	cases := map[string]struct{ file, from, to, want string }{
		"unknown tag":       {"teams/one.md", "tags: [web]", "tags: [mars]", `"mars"`},
		"unknown job tag":   {"jobs/lead.md", "tags: [builds]", "tags: [mars]", `"mars"`},
		"missing job":       {"teams/one.md", "job: lead", "job: ghost", `"ghost"`},
		"bad cron":          {"jobs/lead.md", "tags: [builds]", "tags: [builds]\nschedules:\n  - {cron: 'nope', message: m}", "does not parse"},
		"three schedules":   {"jobs/lead.md", "tags: [builds]", three, "at most 2"},
		"bad key":           {"jobs/lead.md", "key: lead", "key: Lead", "lowercase"},
		"key not file name": {"teams/one.md", "key: one", "key: two", "file's name"},
		"plan no source":    {"plans.yaml", "source: https://x, ", "", "no source"},
		"plan no date":      {"plans.yaml", ", checked: 2026-12-26", "", "no checked date"},
		"bad size":          {"jobs/lead.md", "size: large", "size: huge", "size is"},
		"bad land_by":       {"teams/one.md", "agents:", "rules: {land_by: ghost}\nagents:", "land_by"},
	}
	for name, c := range cases {
		f := base()
		text := string(f[c.file].Data)
		if !strings.Contains(text, c.from) {
			t.Fatalf("%s: fixture has no %q", name, c.from)
		}
		f[c.file] = &fstest.MapFile{Data: []byte(strings.Replace(text, c.from, c.to, 1))}
		if _, err := Load(f, stubCron); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}
