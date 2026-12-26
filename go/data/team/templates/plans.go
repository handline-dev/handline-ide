package templates

import (
	"fmt"
	"io/fs"
	"math"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

type planRule struct {
	TasksPerAgentWeek float64            `yaml:"tasks_per_agent_week"`
	TaskCostUSD       map[string]float64 `yaml:"task_cost_usd"`
	BaseWeekUSD       float64            `yaml:"base_week_usd"`
	BaseFiveHoursUSD  float64            `yaml:"base_five_hours_usd"`
	Fit               float64            `yaml:"fit"`
	WindowsPerDay     float64            `yaml:"windows_per_day"`
	WorkingDays       float64            `yaml:"working_days"`
}

type planFile struct {
	Vendor            string  `yaml:"vendor"`
	Key               string  `yaml:"key"`
	Name              string  `yaml:"name"`
	UsdMonth          int     `yaml:"usd_month"`
	WeekMultiple      float64 `yaml:"week_multiple"`
	FiveHoursMultiple float64 `yaml:"five_hours_multiple"`
	Source            string  `yaml:"source"`
	Checked           string  `yaml:"checked"`
}

func loadPlans(f fs.FS) (planRule, []planFile, error) {
	var doc struct {
		Rule  planRule   `yaml:"rule"`
		Plans []planFile `yaml:"plans"`
	}
	b, err := fs.ReadFile(f, "plans.yaml")
	if err != nil {
		return planRule{}, nil, err
	}
	dec := yaml.NewDecoder(strings.NewReader(string(b)))
	dec.KnownFields(true)
	if err := dec.Decode(&doc); err != nil {
		return planRule{}, nil, fmt.Errorf("plans.yaml: %w", err)
	}
	r := doc.Rule
	if r.TasksPerAgentWeek <= 0 || r.TaskCostUSD["large"] <= 0 || r.TaskCostUSD["small"] <= 0 || r.BaseWeekUSD <= 0 || r.BaseFiveHoursUSD <= 0 ||
		r.Fit <= 0 || r.WindowsPerDay <= 0 || r.WorkingDays <= 0 {
		return r, nil, fmt.Errorf("plans.yaml: every number of the rule is needed")
	}
	for _, p := range doc.Plans {
		if p.Source == "" || p.Checked == "" {
			return r, nil, fmt.Errorf("plans.yaml: plan %q has no source or no checked date", p.Key)
		}
		if _, err := time.Parse("2006-01-02", p.Checked); err != nil {
			return r, nil, fmt.Errorf("plans.yaml: plan %q checked date is not YYYY-MM-DD", p.Key)
		}
		if p.Vendor == "" || p.Key == "" || p.Name == "" || p.UsdMonth <= 0 || p.WeekMultiple <= 0 {
			return r, nil, fmt.Errorf("plans.yaml: plan %q needs vendor, key, name, usd_month and week_multiple", p.Key)
		}
	}
	return r, doc.Plans, nil
}

// smallest is the plan of the first vendor with the lowest price that holds the team's load, or the largest plan when none does. Plans
// are listed smallest first. nil when there are none.
func (r planRule) smallest(cron Cron, c *Catalogue, t Team, plans []planFile) *Plan {
	var week, workDay float64
	for _, a := range t.Agents {
		j, _ := c.Job(a.Job)
		cost := r.TaskCostUSD[j.Size]
		week += r.TasksPerAgentWeek * cost
		for _, s := range a.Schedules {
			runs, _ := cron(s.Cron)
			week += runs * cost
		}
	}
	workDay = week / r.WorkingDays
	var pick *planFile
	for i := range plans {
		p := &plans[i]
		pick = p
		weekFits := week <= r.Fit*r.BaseWeekUSD*p.WeekMultiple
		windowFits := p.FiveHoursMultiple == 0 || workDay/r.WindowsPerDay <= r.Fit*r.BaseFiveHoursUSD*p.FiveHoursMultiple
		if weekFits && windowFits {
			break
		}
	}
	if pick == nil {
		return nil
	}
	return &Plan{Vendor: pick.Vendor, Key: pick.Key, Name: pick.Name, UsdMonth: pick.UsdMonth,
		LoadPct: int(math.Round(100 * week / (r.BaseWeekUSD * pick.WeekMultiple)))}
}
