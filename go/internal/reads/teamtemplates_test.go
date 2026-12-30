package reads

import (
	"testing"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/scheduler/cronspec"
)

func TestTeamTemplatesCarryEachTeamWithItsAgentsPlanAndPicture(t *testing.T) {
	got, err := (&Env{}).teamTemplates(nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	res := got.(map[string]any)
	teams := res["teams"].([]any)
	if len(teams) != 8 || len(res["jobs"].([]any)) < 18 || len(res["tags"].([]any)) == 0 {
		t.Fatalf("%d teams", len(teams))
	}
	solo := map[string]any{}
	for _, tm := range teams {
		if row := tm.(map[string]any); row["key"] == "solo-app" {
			solo = row
		}
	}
	plan, _ := solo["plan"].(map[string]any)
	if solo["picture"] != "solo-app" || plan["key"] != "pro" || len(solo["agents"].([]any)) != 2 {
		t.Errorf("%v", solo)
	}
	// Each agent lands its own work unless a person picks who does, so no team hires one to merge.
	for _, tm := range teams {
		for _, agent := range tm.(map[string]any)["agents"].([]any) {
			if job := agent.(map[string]any)["job"]; job == "merger" {
				t.Errorf("%s hires a merger", tm.(map[string]any)["key"])
			}
		}
	}
}

func TestAnAgentsTemplateShowsItsJobAndWhichSuggestionsItHas(t *testing.T) {
	if agentTemplateView(Ident{}, nil) != nil || agentTemplateView(Ident{Template: "gone", Job: "builder"}, nil) != nil {
		t.Fatal("an agent made by hand, or from a template no longer shipped, has none")
	}
	it := Ident{Name: "api", Template: "web-product", Job: "builder"}
	suggested := cronspec.Schedule{Cron: "0 9 * * 1", Message: "List slow endpoints from last week's logs and open a task for the worst."}
	off := agentTemplateView(it, team.Config{})
	on := agentTemplateView(it, team.Config{"schedules": `[{"cron":"0 9 * * 1","message":"List slow endpoints from last week's logs and open a task for the worst."}]`})
	suggestion := func(v map[string]any) map[string]any { return v["suggestions"].([]any)[0].(map[string]any) }
	if off["job"] != "builder" || suggestion(off)["id"] != cronspec.SID(suggested) || suggestion(off)["on"] != false || suggestion(on)["on"] != true {
		t.Errorf("%v / %v", off, on)
	}
}
