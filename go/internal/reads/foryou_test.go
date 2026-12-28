package reads

import (
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/owners"
	"github.com/handline/handline/go/kit/protected"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/kit/storetest"
)

// seedForYou makes one open item of every kind, and returns their (kind, id) keys.
func seedForYou(t *testing.T, e *Env) []string {
	t.Helper()
	now := time.Now().Unix()
	for _, q := range []storetest.Stmt{ // task 1: a decision raised for the founder (owned by them, its request open); task 2: tagged review, with a comment ask on it; task 3: an agent's own

		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'pick one', 'p1', 'boss', 10, 'boss')"),
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(2, 'look at it', 'w', 'boss', 20, 'boss')"),
		storetest.Q("INSERT INTO tasks(id, title, owner, opened_by, created_at) VALUES(3, 'draft', 'p1', 'boss', 25)"),
		storetest.Q("INSERT INTO task_tags(task_id, tag) VALUES(2, 'review')"),
		storetest.Q("INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 2, 'w', '@human is it right?', 30)"),
		storetest.Q("INSERT INTO board_requests(id, ref, ts, requester, target, body, state, comment_id, edge_ok) VALUES(70, 'aaaaaaaaaaa7', 30, 'w', 'p1', '@human is it right?', 'queued', 7, 1)"),
		storetest.Q("INSERT INTO task_requests(task_id, request_id) VALUES(2, 70)"),
		storetest.Q("INSERT INTO board_requests(id, ref, ts, requester, target, body, state, kind, edge_ok) VALUES(73, 'aaaaaaaaaab3', 10, 'boss', 'p1', 'pick one', 'queued', 'task', 1)"),
		storetest.Q("INSERT INTO task_requests(task_id, request_id) VALUES(1, 73)"), // an ask on no task, and a say (nothing asked)

		storetest.Q("INSERT INTO board_requests(id, ref, ts, requester, target, body, state, kind, edge_ok) VALUES(71, 'aaaaaaaaaaa8', 40, 'w', 'p1', 'which colour?', 'queued', 'ask', 1)"),
		storetest.Q("INSERT INTO board_requests(id, ref, ts, requester, target, body, state, kind, edge_ok, landed_at) VALUES(72, 'aaaaaaaaaaa9', 41, 'w', 'p1', 'fyi', 'landed', 'say', 1, 41)"),
		storetest.Q("INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES('bob', 'permission', 'fp1', 't', '[]', '{\"tool\":\"Bash\",\"command\":\"ls\"}', ?, ?)", now-100, now)} {
		run(t, e, q.Text, q.Args...)
	}
	putProposal(t, e, "0000000b", proposalFile("0000000b", "proposed", 50, 0, ""))
	db.SetCursor(e.DB, "disk_full_since", 60)
	db.SetCursor(e.DB, "disk_full_free", 3<<30)
	return []string{"task\x001", "comment\x007", "comment\x00aaaaaaaaaaa8", "prompt\x00fp1", "proposal\x0011", "machine\x00disk"}
}

func forYou(t *testing.T, e *Env) (map[string]map[string]any, int) {
	t.Helper()
	items, count, err := e.ForYou()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, it := range items {
		out[it["kind"].(string)+"\x00"+it["id"].(string)] = it
	}
	return out, count
}

func TestForYouListsEveryKindOfItemAndCountsThem(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	keys := seedForYou(t, e)
	got, count := forYou(t, e)
	if len(got) != len(keys) || count != len(keys)-1 { // the full disk is an alert, in no badge
		t.Fatalf("%d items, count %d, want %d: %v", len(got), count, len(keys), got)
	}
	for key, need := range map[string]string{"task\x001": NeedDecision, "comment\x007": NeedQuestion, "comment\x00aaaaaaaaaaa8": NeedQuestion,
		"prompt\x00fp1": NeedPermission, "proposal\x0011": NeedProposal, "machine\x00disk": NeedAlert} {
		it := got[key]
		if it == nil || it["need"] != need || it["title"] == "" || it["since"] == nil {
			t.Errorf("%q: %v", key, it)
		}
	}
	if got["prompt\x00fp1"]["agent"] != "bob" || got["prompt\x00fp1"]["title"] != "ls" || got["comment\x007"]["agent"] != "w" || got["machine\x00disk"]["agent"] != nil {
		t.Errorf("who asks, and the title: %v", got)
	}
	if _, ok := got["task\x003"]; ok {
		t.Errorf("a draft is not asked of the founder")
	}
	items, _, _ := e.ForYou()
	for i := 1; i < len(items); i++ {
		if a, b := items[i-1]["since"].(string), items[i]["since"].(string); a < b {
			t.Errorf("newest first: %s after %s", a, b)
		}
	}
}

func TestEachKindLeavesTheCountWhenItIsAnswered(t *testing.T) {
	e := testEnv(t)
	keys := seedForYou(t, e)
	for i, q := range []sqltext.SQL{
		"UPDATE tasks SET done_evidence = 'x', done_at = 70 WHERE id = 1; UPDATE board_requests SET state = 'landed' WHERE id = 73",
		"UPDATE board_requests SET state = 'landed' WHERE id = 70",
		"UPDATE board_requests SET state = 'landed' WHERE id = 71",
		"UPDATE p_7031.prompt_blocks SET gone_at = 1 WHERE fingerprint = 'fp1'",
		"",
		"DELETE FROM cursors WHERE name = 'disk_full_since'",
	} {
		if q != "" {
			run(t, e, q)
		} else {
			putProposal(t, e, "0000000b", proposalFile("0000000b", "rejected", 50, 80, ""))
		}
		got, count := forYou(t, e)
		if want := max(0, len(keys)-i-2); count != want || got[keys[i]] != nil { // the full disk, last, is in no count
			t.Errorf("after closing %q: count %d, want %d, still %v", keys[i], count, want, got[keys[i]])
		}
	}
}

// deferNav keeps the founder's Later pref, given now as the JSON of nav.later.
func deferNav(t *testing.T, e *Env, later string) { deferNavAt(t, e, later, time.Now().Unix()) }

// deferNavAt is deferNav given at the time at.
func deferNavAt(t *testing.T, e *Env, later string, at int64) {
	t.Helper()
	var entries map[string]map[string]any
	if err := json.Unmarshal([]byte(later), &entries); err != nil {
		t.Fatal(err)
	}
	for _, l := range entries {
		l["at"] = stamp(at)
	}
	b, err := json.Marshal(entries)
	if err != nil {
		t.Fatal(err)
	}
	later = string(b)
	run(t, e, `INSERT INTO prefs(person, nav, updated_at) VALUES('p1', `+"?"+`, 0) ON CONFLICT(person) DO UPDATE SET nav = excluded.nav`, `{"later":`+later+`}`)
}

func stamp(sec int64) string { return time.Unix(sec, 0).UTC().Format(time.RFC3339) }

func TestADeferredItemIsListedWithItsLaterAndLeftOutOfTheCount(t *testing.T) {
	e := testEnv(t)
	seedForYou(t, e)
	now := time.Now().Unix()
	run(t, e, "UPDATE tasks SET queued_by = 'boss' WHERE id = 3")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(3, 1, 'p1', 'decide', 'boss', 25)")
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(4, 'waited on', 'w', 'boss', 5, 'boss')")
	deferNav(t, e, `{"task:1":{"until":"`+stamp(now+3600)+`"},"comment:7":{"after_task":4},"machine:disk":{"until":"`+stamp(now+60)+`"}}`)
	got, count := forYou(t, e)
	if count != 4 || len(got) != 7 {
		t.Fatalf("count %d of %d: %v", count, len(got), got)
	}
	for key, want := range map[string]string{
		"task\x001":               "map[until:" + stamp(now+3600) + "]",
		"comment\x007":            "map[after_task:4]",
		"machine\x00disk":         "map[until:" + stamp(now+60) + "]",
		"comment\x00aaaaaaaaaaa8": "map[]",
	} {
		l, _ := got[key]["later"].(map[string]any)
		if fmt.Sprint(l) != want {
			t.Errorf("%q: later %v, want %v", key, l, want)
		}
	}
}

func TestADeferralThatIsOverLeavesItsItemInTheCount(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	seedForYou(t, e)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, done_evidence) VALUES(4, 'finished', 'w', 'boss', 5, 'boss', 'ok')")
	deferNav(t, e, `{"task:1":{"until":"`+stamp(now-1)+`"},"comment:7":{"after_task":4},"machine:disk":{"after_task":99}}`)
	got, count := forYou(t, e)
	if count != 5 || got["task\x001"]["later"] != nil || got["comment\x007"]["later"] != nil || got["machine\x00disk"]["later"] != nil {
		t.Fatalf("count %d: a time past, a task done, a task that is none: %v", count, got)
	}
}

// An ask its agent dated is put off until that time, then back, dated when it came back; the founder's own Later wins over the day both
// ways, and a newer ask ends it.
func TestADatedAskAndTheFoundersLater(t *testing.T) {
	t.Parallel()
	now := time.Now().Unix()
	day, hour := now+86400, int64(3600)
	until := func(at int64) string { return `{"task:1":{"until":"` + stamp(at) + `"}}` }
	for name, c := range map[string]struct {
		from  any    // the turn's day
		later string // the founder's entry, given at
		at    int64
		want  string // the item's later, else its since
	}{
		"no day":                            {nil, "", 0, stamp(500)},
		"a day to come":                     {day, "", 0, "map[until:" + stamp(day) + "]"},
		"a day that came":                   {now - hour, "", 0, stamp(now - hour)},
		"put off past the agent's day":      {now - hour, until(day), now - 2*hour, "map[until:" + stamp(day) + "]"},
		"brought back before it":            {day, until(now - 5), now - 5, stamp(now - 5)},
		"back at the founder's time":        {nil, until(now - hour), 600, stamp(now - hour)},
		"put off before the newest ask":     {nil, until(day), 800, stamp(900)},
		"put off, then asked again dated":   {day + 1, until(day), 800, "map[until:" + stamp(day+1) + "]"},
		"brought back, then asked dated":    {day, until(700), 700, "map[until:" + stamp(day) + "]"},
		"put off until a task that is done": {nil, `{"task:1":{"after_task":4}}`, 1000, stamp(2000)},
	} {
		e := testEnv(t)
		run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by, done_evidence, done_at) VALUES(1, 'move it', 'w', 'boss', 10, 'boss', NULL, NULL), "+
			"(4, 'waited on', 'w', 'boss', 5, 'boss', 'ok', 2000)")
		asked := 500
		if c.at == 800 || c.at == 700 {
			asked = 900
		}
		run(t, e, "INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(8, 1, 'w', 'move the domain', ?)", asked)
		run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since, comment, from_at) VALUES(1, 1, 'p1', '', 'w', 500, 8, ?)", c.from)
		if c.later != "" {
			deferNavAt(t, e, c.later, c.at)
		}
		items, count := forYou(t, e)
		it := items["task\x001"]
		got, off := fmt.Sprint(it["since"]), it["later"] != nil
		if off {
			got = fmt.Sprint(it["later"])
		}
		if got != c.want || off == (count == 1) {
			t.Errorf("%s: %s in a count of %d, want %s", name, got, count, c.want)
		}
	}
}

// A task row in Requests is dated when the founder's turn came on it, not when the task was made; a task the founder only holds, with
// no turn on it and nothing asked, is not theirs to answer and is not listed.
func TestAFoundersTurnRowIsDatedWhenTheTurnCame(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	run(t, e, "INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(1, 'ship it?', 'w', 'boss', 10, 'boss'), "+
		"(2, 'pick one', 'p1', 'boss', 20, 'boss')")
	run(t, e, "INSERT INTO task_turns(task_id, pos, agent, ask, pushed_by, since) VALUES(1, 1, 'cy', 'look', 'w', 300), (1, 2, 'p1', 'decide', 'cy', 500)")
	got, _ := forYou(t, e)
	if it := got["task\x001"]; it == nil || it["since"] != stamp(500) {
		t.Errorf("the top turn's time: %v", it)
	}
	if it := got["task\x002"]; it != nil {
		t.Errorf("a task the founder only holds is listed: %v", it)
	}
}

// A member sees none of the founder's items, and no proposal or machine need: those are an owner's. An owner sees the owner's items,
// not the founder's own asks, nor a prompt of an agent of the founder's.
func TestAMembersForYouHoldsOnlyTheirOwn(t *testing.T) {
	e := testEnv(t)
	seedForYou(t, e)
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	putProposal(t, e, "0000000c", proposalFile("0000000c", "approved", 55, 0, "error: \"read-only\"\n")) // its apply failed
	if got, count := forYou(t, e.For("p2")); len(got) != 0 || count != 0 {
		t.Fatalf("Kim the member sees %v", got)
	}
	run(t, e, "UPDATE people SET role = 'owner' WHERE id = 2")
	if got, _ := forYou(t, e.For("p2")); len(got) != 0 {
		t.Fatalf("Kim, an owner only by the database, sees %v", got)
	}
	if err := owners.Keep(protected.New(e.Home), "p2", "owner"); err != nil {
		t.Fatal(err)
	}
	got, _ := forYou(t, e.For("p2"))
	if len(got) != 3 || got["proposal\x0011"] == nil || got["proposal\x0012"] == nil || got["machine\x00disk"] == nil {
		t.Fatalf("Kim the owner sees %v", got)
	}
}

// A prompt is the turn of the person whose seat its agent is, an owner's or a member's: each is asked for their own agents' prompts
// only, and a prompt that no longer stands leaves the one it was for.
func TestEachPersonIsAskedForTheirOwnAgentsPrompts(t *testing.T) {
	e := testEnv(t)
	now := time.Now().Unix()
	run(t, e, "INSERT INTO people(id, display_name, role, created_at) VALUES(2, 'Kim', 'member', 0)")
	run(t, e, "INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'shop', '', 0)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(5, 1, 'ui', 'p1', 0)")
	run(t, e, "INSERT INTO agents(id, workspace, name, owner, created_at, hired_from) VALUES(6, 1, 'ui-2', 'p2', 0, 'a5')")
	run(t, e, "INSERT INTO p_7031.prompt_blocks(agent, kind, fingerprint, title, panel, detail, first_seen, last_seen) VALUES('a5', 'permission', 'mine', 't', '[]', '{}', ?1, ?1), ('a6', 'permission', 'kims', 't', '[]', '{}', ?1, ?1)", now)
	for person, want := range map[string]string{"p1": "prompt\x00mine", "p2": "prompt\x00kims"} {
		got, count := forYou(t, e.For(person))
		if len(got) != 1 || got[want] == nil || count != 1 {
			t.Errorf("%s is asked %v (count %d), want only %q", person, got, count, want)
		}
	}
	run(t, e, "UPDATE p_7031.prompt_blocks SET gone_at = 1 WHERE fingerprint = 'kims'")
	if got, count := forYou(t, e.For("p2")); len(got) != 0 || count != 0 {
		t.Errorf("an answered prompt is still asked of Kim: %v", got)
	}
}
