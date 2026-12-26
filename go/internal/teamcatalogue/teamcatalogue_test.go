package teamcatalogue

import "testing"

func TestTheShippedCatalogueLoadsWithItsSeedTeams(t *testing.T) {
	c := Shipped()
	if len(c.Teams) != 8 || len(c.Jobs) < 18 {
		t.Fatalf("%d teams, %d jobs", len(c.Teams), len(c.Jobs))
	}
	for _, team := range c.Teams {
		if team.Plan == nil || team.Plan.Vendor != "claude" || team.SizeTag == "" || team.Agents[0].Job != "lead" {
			t.Errorf("%s: %+v", team.Key, team)
		}
	}
}

func TestEachSeedTeamNamesItsSmallestPlanAndLoad(t *testing.T) {
	want := map[string]struct {
		plan string
		pct  int
	}{"solo-app": {"pro", 62}, "web-product": {"max", 28}, "product-company": {"max", 57}, "app-marketing": {"max", 15}}
	for key, w := range want {
		team, ok := Shipped().Team(key)
		if !ok || team.Plan.Key != w.plan || team.Plan.LoadPct != w.pct {
			t.Errorf("%s: %+v", key, team.Plan)
		}
	}
}

func TestATeamsTagsAreWhatItWritesWhatItsJobsAddAndItsSize(t *testing.T) {
	team, _ := Shipped().Team("web-product")
	if len(team.Tags) != 2 || team.SizeTag != "small-team" || len(team.WorkTags) == 0 {
		t.Errorf("%+v", team)
	}
	solo, _ := Shipped().Team("solo-app")
	if solo.SizeTag != "solo" {
		t.Errorf("%s", solo.SizeTag)
	}
}

func TestAnAgentTakesItsTeamsScheduleInPlaceOfItsJobs(t *testing.T) {
	team, _ := Shipped().Team("phone-app")
	for _, a := range team.Agents {
		if a.Name == "api" && len(a.Schedules) != 0 {
			t.Errorf("api writes none: %+v", a.Schedules)
		}
		if a.Name == "ios" && len(a.Schedules) != 1 {
			t.Errorf("ios keeps its job's: %+v", a.Schedules)
		}
	}
}
