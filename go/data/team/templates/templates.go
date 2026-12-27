// Package templates is the catalogue of team templates shipped with Handline: fixed data in the binary, built from reusable job
// templates. A team template names its jobs, a job holds the role, what it does and the schedules it could run. Nothing here calls a
// model, and no text lives in code: a translation is a sibling file.
package templates

import (
	"embed"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

//go:embed tags.yaml markers.yaml plans.yaml jobs teams
var shipped embed.FS

// Files is the catalogue shipped in the binary, for Load.
var Files fs.FS = shipped

// Cron says how often a cron expression fires: its runs a week on average, false when it does not parse. The cron parser lives in a
// module this one cannot import, so whoever loads the catalogue passes it.
type Cron func(expr string) (runsPerWeek float64, ok bool)

// MaxSchedules is the most schedules a job or an agent of a team holds.
const MaxSchedules = 2

// Schedule is one suggested schedule: off at hire.
type Schedule struct {
	Cron    string `yaml:"cron"`
	Message string `yaml:"message"`
}

// Job is one agent template; Role is its Markdown body, the role prompt an agent is hired with.
type Job struct {
	Key      string     `yaml:"key"`
	Title    string     `yaml:"title"`
	Does     string     `yaml:"does"`
	WorkFrom string     `yaml:"work_from"`
	Owns     string     `yaml:"owns"`
	DoesNot  string     `yaml:"does_not"`
	Size     string     `yaml:"size"`
	Effort   string     `yaml:"effort"`
	Tags     []string   `yaml:"tags"`
	Schedule []Schedule `yaml:"schedules"`
	Role     string     `yaml:"-"`
}

// Agent is one agent of a team template, with what it takes from its job resolved: Owns and Schedules are the team's own when it
// writes them.
type Agent struct {
	Job       string
	Name      string
	Owns      string
	Does      string
	Schedules []Schedule
}

// Plan is the smallest plan that runs the team: LoadPct is its weekly load as a share of that plan's week.
type Plan struct {
	Vendor, Key, Name string
	UsdMonth, LoadPct int
}

// Team is one team template. Tags are what it makes as written; WorkTags and SizeTag are computed at load.
type Team struct {
	Key, Title, Line string
	// NotSuggested is a team team.suggest never picks.
	NotSuggested bool
	Tags         []string
	WorkTags     []string
	SizeTag      string
	Agents       []Agent
	Rules        map[string]string
	Text         string
	Plan         *Plan
}

// Catalogue is every template, loaded and checked.
type Catalogue struct {
	Teams []Team
	Jobs  []Job
	Tags  Tags
}

// Tags is the vocabulary by facet: tag key to the label shown.
type Tags struct {
	Make, Work, Size map[string]string `yaml:",flow"`
}

// Team is the team template of that key.
func (c *Catalogue) Team(key string) (Team, bool) {
	for _, t := range c.Teams {
		if t.Key == key {
			return t, true
		}
	}
	return Team{}, false
}

// Job is the job template of that key.
func (c *Catalogue) Job(key string) (Job, bool) {
	for _, j := range c.Jobs {
		if j.Key == key {
			return j, true
		}
	}
	return Job{}, false
}

var keyForm = regexp.MustCompile(`^[a-z][a-z0-9]*(-[a-z0-9]+)*$`)

type teamFile struct {
	Key    string            `yaml:"key"`
	Title  string            `yaml:"title"`
	Line   string            `yaml:"line"`
	Tags   []string          `yaml:"tags"`
	Agents []agentFile       `yaml:"agents"`
	Rules  map[string]string `yaml:"rules"`
	// Suggest false keeps the team out of team.suggest: it is not told by what a folder holds.
	Suggest *bool `yaml:"suggest"`
}

type agentFile struct {
	Job       string      `yaml:"job"`
	Name      string      `yaml:"name"`
	Owns      string      `yaml:"owns"`
	Schedules *[]Schedule `yaml:"schedules"`
}

// split is a file's front matter and the Markdown after it.
func split(name string, b []byte, into any) (string, error) {
	text := string(b)
	rest, ok := strings.CutPrefix(text, "---\n")
	front, body, found := strings.Cut(rest, "\n---\n")
	if !ok || !found {
		return "", fmt.Errorf("%s: no front matter between --- lines", name)
	}
	dec := yaml.NewDecoder(strings.NewReader(front))
	dec.KnownFields(true)
	if err := dec.Decode(into); err != nil {
		return "", fmt.Errorf("%s: %w", name, err)
	}
	return strings.TrimSpace(body), nil
}

func readDir(f fs.FS, dir string) ([]string, error) {
	names, err := fs.Glob(f, dir+"/*.md")
	if err != nil {
		return nil, err
	}
	return names, nil
}

func checkSchedules(cron Cron, name string, list []Schedule) error {
	for i := range list { // a schedule's id is taken over its squeezed text, so the catalogue keeps it squeezed
		list[i].Cron = strings.Join(strings.Fields(list[i].Cron), " ")
		list[i].Message = strings.Join(strings.Fields(list[i].Message), " ")
	}
	if len(list) > MaxSchedules {
		return fmt.Errorf("%s: %d schedules, at most %d", name, len(list), MaxSchedules)
	}
	for _, s := range list {
		if _, ok := cron(s.Cron); !ok {
			return fmt.Errorf("%s: cron %q does not parse", name, s.Cron)
		}
		if strings.TrimSpace(s.Message) == "" {
			return fmt.Errorf("%s: a schedule has no message", name)
		}
	}
	return nil
}

// Load reads and checks the catalogue in f.
func Load(f fs.FS, cron Cron) (*Catalogue, error) {
	c := &Catalogue{}
	tb, err := fs.ReadFile(f, "tags.yaml")
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(tb, &c.Tags); err != nil {
		return nil, fmt.Errorf("tags.yaml: %w", err)
	}
	if err := c.loadJobs(f, cron); err != nil {
		return nil, err
	}
	rule, plans, err := loadPlans(f)
	if err != nil {
		return nil, err
	}
	if err := c.loadTeams(f, cron, rule, plans); err != nil {
		return nil, err
	}
	return c, nil
}

func (c *Catalogue) loadJobs(f fs.FS, cron Cron) error {
	known := func(facet map[string]string, tag string) bool { _, ok := facet[tag]; return ok }
	jobNames, err := readDir(f, "jobs")
	if err != nil {
		return err
	}
	for _, n := range jobNames {
		b, err := fs.ReadFile(f, n)
		if err != nil {
			return err
		}
		var j Job
		if j.Role, err = split(n, b, &j); err != nil {
			return err
		}
		if !keyForm.MatchString(j.Key) || j.Key != strings.TrimSuffix(path.Base(n), ".md") {
			return fmt.Errorf("%s: key %q is the file's name, lowercase and dashed", n, j.Key)
		}
		if j.Title == "" || j.Does == "" || j.Role == "" || !slices.Contains([]string{"lead", "schedule", "person"}, j.WorkFrom) {
			return fmt.Errorf("%s: title, does, a role and work_from (lead, schedule or person) are needed", n)
		}
		if j.Size != "large" && j.Size != "small" {
			return fmt.Errorf("%s: size is large or small", n)
		}
		for _, t := range j.Tags {
			if !known(c.Tags.Work, t) {
				return fmt.Errorf("%s: tag %q is not a kind-of-work tag in tags.yaml", n, t)
			}
		}
		if err := checkSchedules(cron, n, j.Schedule); err != nil {
			return err
		}
		c.Jobs = append(c.Jobs, j)
	}
	return nil
}

func (c *Catalogue) loadTeams(f fs.FS, cron Cron, rule planRule, plans []planFile) error {
	known := func(facet map[string]string, tag string) bool { _, ok := facet[tag]; return ok }
	teamNames, err := readDir(f, "teams")
	if err != nil {
		return err
	}
	for _, n := range teamNames {
		b, err := fs.ReadFile(f, n)
		if err != nil {
			return err
		}
		var tf teamFile
		text, err := split(n, b, &tf)
		if err != nil {
			return err
		}
		if !keyForm.MatchString(tf.Key) || tf.Key != strings.TrimSuffix(path.Base(n), ".md") {
			return fmt.Errorf("%s: key %q is the file's name, lowercase and dashed", n, tf.Key)
		}
		if tf.Title == "" || tf.Line == "" || len(tf.Agents) == 0 {
			return fmt.Errorf("%s: title, line and agents are needed", n)
		}
		t := Team{Key: tf.Key, Title: tf.Title, Line: tf.Line, Tags: tf.Tags, Rules: tf.Rules, Text: text, NotSuggested: tf.Suggest != nil && !*tf.Suggest}
		for _, tag := range tf.Tags {
			if !known(c.Tags.Make, tag) {
				return fmt.Errorf("%s: tag %q is not a what-you-make tag in tags.yaml", n, tag)
			}
		}
		names := map[string]bool{}
		for _, af := range tf.Agents {
			j, ok := c.Job(af.Job)
			if !ok {
				return fmt.Errorf("%s: job %q has no file in jobs", n, af.Job)
			}
			a := Agent{Job: j.Key, Name: af.Name, Owns: j.Owns, Does: j.Does, Schedules: j.Schedule}
			if af.Owns != "" {
				a.Owns = af.Owns
			}
			if af.Schedules != nil {
				a.Schedules = *af.Schedules
			}
			if err := checkSchedules(cron, n, a.Schedules); err != nil {
				return err
			}
			key := a.Name
			if key == "" {
				key = a.Job
			}
			if names[key] {
				return fmt.Errorf("%s: two agents are named %q", n, key)
			}
			names[key] = true
			t.Agents = append(t.Agents, a)
			for _, tag := range j.Tags {
				if !slices.Contains(t.WorkTags, tag) {
					t.WorkTags = append(t.WorkTags, tag)
				}
			}
		}
		for k, v := range t.Rules {
			if k == "land_by" && !names[v] {
				return fmt.Errorf("%s: land_by %q is not an agent of the team", n, v)
			}
		}
		slices.Sort(t.WorkTags)
		switch len(t.Agents) {
		case 1, 2:
			t.SizeTag = "solo"
		case 3, 4, 5:
			t.SizeTag = "small-team"
		default:
			t.SizeTag = "large-team"
		}
		t.Plan = rule.smallest(cron, c, t, plans)
		c.Teams = append(c.Teams, t)
	}
	return nil
}

// AgentFor is the agent of the team that an agent hired for job and now named name is: the one of that job with that name, else the
// first of the job. ok false when the team has none of that job.
func (t Team) AgentFor(job, name string) (Agent, bool) {
	var found Agent
	ok := false
	for _, a := range t.Agents {
		if a.Job == job && (!ok || a.Name == name) {
			found, ok = a, true
		}
	}
	return found, ok
}
