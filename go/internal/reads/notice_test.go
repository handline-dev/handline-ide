package reads

import (
	"fmt"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/sqltext"
	"github.com/handline/handline/go/scheduler/sysres"
)

// seedNotices makes the rows of a real board: two workspaces, an agent in each, a task of each, a run proposal on one, a Ready on the
// other, a prompt, a question in a comment, a story, and the disk warning.
func seedNotices(t *testing.T, e *Env) {
	t.Helper()
	for _, q := range []sqltext.SQL{
		"INSERT INTO workspaces(id, name, folder, created_at) VALUES(1, 'handline', '', 0), (2, 'harbor', '', 0)",
		"INSERT INTO agents(id, workspace, name, owner, created_at) VALUES(8, 1, 'ui', 'p1', 0), (67, 2, 'build-2', 'p1', 0)",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(10788, 'Feedback endpoint: make the in-app note arrive', 'a67', 'a2', 1, 'a2')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(10806, " +
			"'One board on every device; Add workspace makes the project on the machine it picks', 'a8', 'p1', 1, 'p1')",
		"INSERT INTO tasks(id, title, owner, opened_by, created_at, queued_by) VALUES(10900, " +
			"'Run `npx wrangler d1 execute` from /srv/harbor-web at 6c35aad (T10788) for <@a8> in apps/web/src', 'a67', 'a2', 1, 'a2')", // local-ref-ok: a body drops it
		"INSERT INTO task_comments(id, task_id, author, body, created_at) VALUES(7, 10900, 'a67', '@human which one?', 1)",
		"INSERT INTO agent_state(agent, state, updated, current_task) VALUES('a8', 'BUSY', 1, 10806)",
	} {
		run(t, e, q)
	}
	putProposal(t, e, "0000000b", "id: \"0000000b\"\nkind: run\nagent: a67\nrequested_by: a67\nwhy: \"deploy with wrangler\"\ncreated: 5\n"+
		"state: proposed\nset.command: \"npx wrangler pages deploy\"\ntask: 10788\n")
	putProposal(t, e, "0000000c", "id: \"0000000c\"\nkind: rules\nagent: a8\nrequested_by: a8\nwhy: \"Keep messages short\"\ncreated: 5\nstate: proposed\n")
	putProposal(t, e, "0000000d", "id: \"0000000d\"\nkind: bundle\nagent: a8\nrequested_by: a8\nwhy: \"two\"\ncreated: 5\nstate: proposed\n"+
		"i0.kind: rules\ni0.agent: a8\ni1.kind: rules\ni1.agent: a67\n")
}

func TestProposalNoticeCarriesTheSubjectOnlyWhenPlainAllowCanAnswer(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	seedNotices(t, e)
	cases := []struct {
		kind, fields, title string
		allows              bool
	}{
		{"run", "set.command: echo ready\n", "Allow a command", true},
		{"settings", "set.model: example\n", "Allow a settings change", true},
		{"context", "set.role: new\n", "Allow a prompt change", false},
		{"context", "set.rules: new\n", "Allow a rules change", false},
		{"context", "set.rules: new\nset.base: new\n", "Allow a prompt change", false},
		{"bundle", "i0.kind: rules\ni1.kind: context\ni1.set.rules: new\n", "Allow 2 changes", false},
		{"secret", "set.names: EXAMPLE\n", "Allow secrets", false},
		{"secret", "set.remove: EXAMPLE\n", "Allow secrets", true},
	}
	for index, c := range cases {
		id := 20 + index
		file := fmt.Sprintf("%08x", id)
		putProposal(t, e, file, fmt.Sprintf("id: %q\nkind: %s\nagent: a8\nstate: proposed\n", file, c.kind)+c.fields)
	}
	for index, c := range cases {
		id := 20 + index
		n := notice(t, e, forYouItem("proposal", fmt.Sprint(id), 0, "a8", c.kind, NeedProposal, nil))
		if n["kind"] != "allow" || n["title"] != c.title+" · handline" {
			t.Errorf("%s %d: notice kind or title %v", c.kind, id, n)
		}
		subject, hasSubject := n["subject"]
		if !c.allows {
			if hasSubject {
				t.Errorf("%s %d carries a subject", c.kind, id)
			}
			continue
		}
		listed := e.ProposalView(fmt.Sprintf("%08x", id))["subject"]
		if !hasSubject || listed == "" || subject != listed {
			t.Errorf("%s %d: notice subject %v, listed subject %v", c.kind, id, subject, listed)
		}
	}
	if n := notice(t, e, forYouItem("prompt", "fp1", 0, "a8", "command", NeedPermission, nil)); n["kind"] != "allow" || n["subject"] != nil {
		t.Fatalf("permission prompt: %v", n)
	}
}

func TestProposalNoticeLeavesOutTheSubjectWhenItsIDIsAmbiguous(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	putProposal(t, e, "0000000b", "id: \"0000000b\"\nkind: run\nagent: a8\nstate: proposed\n")
	putProposal(t, e, "0000000c", "id: \"0000000b\"\nkind: context\nagent: a8\nstate: proposed\n")
	n := notice(t, e, forYouItem("proposal", "11", 0, "a8", "run", NeedProposal, nil))
	if _, exists := n["subject"]; exists {
		t.Fatalf("ambiguous proposal can be allowed from its notice: %v", n)
	}
}

func TestPreferencesProposalUsesTheReviewNoticeSetting(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	putProposal(t, e, "0000000b", "id: \"0000000b\"\nkind: preferences\nagent: "+e.person()+"\nstate: proposed\n")
	item := forYouItem("proposal", "11", 0, "", "preferences", NeedProposal, nil)
	settings := paths.ConfigFile(e.Home)
	if err := os.WriteFile(settings, []byte("push_allow: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := notice(t, e, item); got["kind"] != NoticeReview || got["title"] != "Review your preferences" || got["subject"] != nil {
		t.Fatalf("preferences review notice: %v", got)
	}
	if err := os.WriteFile(settings, []byte("push_review: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got := notice(t, e, item); got != nil {
		t.Fatalf("preferences review is off: %v", got)
	}
}

func notice(t *testing.T, e *Env, it map[string]any) map[string]any {
	t.Helper()
	n, err := e.Notice(it)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

// Each kind's notice says what to do and where, and "<agent>: <task title>" from the rows; the id is one per task.
func TestNoticeOfEachKindSaysWhatToDoAndWhere(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	seedNotices(t, e)
	machine := sysres.MachineName()
	for name, c := range map[string]struct {
		it                    map[string]any
		id, kind, title, body string
	}{
		"run proposal": {forYouItem("proposal", "11", 0, "a67", "run", NeedProposal, nil), "proposal:11", "allow", "Allow a command · harbor",
			"build-2: Feedback endpoint: make the in-app note arrive"},
		"rules proposal": {forYouItem("proposal", "12", 0, "a8", "rules", NeedProposal, nil), "proposal:12", "allow", "Allow a rules change · handline",
			"ui: Keep messages short"},
		"bundle": {forYouItem("proposal", "13", 0, "2 changes", "bundle", NeedProposal, nil), "proposal:13", "allow", "Allow 2 changes · handline", "ui: two"},
		"permission prompt": {forYouItem("prompt", "fp1", 0, "a8", "rm -rf build", NeedPermission, nil), "prompt:fp1", "allow", "Allow a command · handline",
			"ui: One board on every device; Add workspace makes the project on the machine it picks"},
		"question prompt": {forYouItem("prompt", "fp2", 0, "a8", "Pick one", NeedDecision, nil), "prompt:fp2", "decide", "Decide · handline",
			"ui: One board on every device; Add workspace makes the project on the machine it picks"},
		"Ready": {forYouItem("task", "10806", 10806, "a8", "One board", NeedApproval, nil), "task:10806", "review", "Approve · handline",
			"ui: One board on every device; Add workspace makes the project on the machine it picks"},
		"turn": {forYouItem("task", "10788", 10788, "a67", "Feedback", NeedDecision, nil), "task:10788", "decide", "Decide · harbor",
			"build-2: Feedback endpoint: make the in-app note arrive"},
		"comment ask": {forYouItem("comment", "7", 10900, "a67", "which one?", NeedQuestion, nil), "task:10900", "decide", "Answer · harbor",
			"build-2: Run from at for @ui in"},
		"ask on no task": {forYouItem("comment", "aaaaaaaaaaa8", 0, "a8", "which colour?", NeedQuestion, nil), "comment:aaaaaaaaaaa8", "decide",
			"Answer · handline", "ui: which colour?"},
		"machine": {forYouItem("machine", "login:account2", 0, nil, "Claude account2 needs logging in", NeedAlert, nil), "machine:login:account2", "by_hand",
			"Do by hand · " + machine, "Claude account2 needs logging in"},
	} {
		n := notice(t, e, c.it)
		if n["id"] != c.id || n["kind"] != c.kind || n["title"] != c.title || n["body"] != c.body || n["silent"] != false {
			t.Errorf("%s: %v", name, n)
		}
	}
	done, err := e.DoneNotice(10806)
	if err != nil {
		t.Fatal(err)
	}
	if done["id"] != "task:10806" || done["kind"] != "done" || done["title"] != "Done · handline" || done["silent"] != true ||
		done["body"] != "ui: One board on every device; Add workspace makes the project on the machine it picks" {
		t.Errorf("done: %v", done)
	}
}

// A body is one line of plain words cut near 180 characters, with no command, path, sha, task number, link or key.
func TestNoticeLineDropsCommandsPathsShasAndTaskNumbers(t *testing.T) {
	for in, want := range map[string]string{
		"Deploy: run `pnpm test` in /srv/app at 6c35aad (T10788)":                 "Deploy: run in at", // local-ref-ok: a body drops it
		"see https://x.dev/p and ~/notes and #9568, zz_abcdefghijklmnopqrstuvwx1": "see and and",
		"**Ship** the feedback note\nto the phone":                                "Ship the feedback note to the phone",
		"deadbeef is a word, 2026 a year":                                         "deadbeef is a word, 2026 a year",
		"Fix go/internal/push/foryou.go withdraw and apps/web/src":                "Fix withdraw and",
		"Deploy:\n```bash\nrm -rf x && git push\n```\ndone":                       "Deploy: done",
		"key abc_defghijklmnopqrstuvwxyz and key=sk-abc123":                       "key and",
		"At 6C35AAD1, see T10788's note, on/off stays":                            "At see note, on/off stays", // local-ref-ok: a body drops it
	} {
		if got := noticeLine(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
	long := noticeLine(strings.Repeat("words ", 60))
	if r := []rune(long); len(r) > 181 || len(r) < 150 || !strings.HasSuffix(long, "words…") {
		t.Errorf("cut: %d %q", len(r), long)
	}
}

// A kind switched off has no notice and the others stay; sound off makes every notice silent.
func TestNoticeOfASwitchedOffKindIsNoneAndSoundOffIsSilent(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	seedNotices(t, e)
	review, decide := forYouItem("task", "10806", 10806, "a8", "x", NeedApproval, nil), forYouItem("task", "10788", 10788, "a67", "x", NeedDecision, nil)
	if err := os.WriteFile(paths.ConfigFile(e.Home), []byte("push_review: false\npush_done: false\npush_sound: false\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if n := notice(t, e, review); n != nil {
		t.Errorf("review is off: %v", n)
	}
	if n, err := e.DoneNotice(10806); n != nil || err != nil {
		t.Errorf("done is off: %v %v", n, err)
	}
	if n := notice(t, e, decide); n == nil || n["silent"] != true {
		t.Errorf("decide stays, silent: %v", n)
	}
	vals := settingsreg.ClusterValues(e.Home, e.DB)
	for _, k := range NoticeKinds {
		if want := k != NoticeReview && k != NoticeDone; vals[noticeSwitch[k].Name] != want {
			t.Errorf("setting %s: %v", noticeSwitch[k].Name, vals[noticeSwitch[k].Name])
		}
	}
}

// No body made from the seeded rows carries a command, path, sha or task number.
func TestNoNoticeBodyCarriesACommandPathOrSha(t *testing.T) {
	t.Parallel()
	e := testEnv(t)
	seedNotices(t, e)
	if err := db.SetCursor(e.DB, "disk_full_since", 60); err != nil {
		t.Fatal(err)
	}
	if err := db.SetCursor(e.DB, "disk_full_free", 3<<30); err != nil {
		t.Fatal(err)
	}
	items, _, err := e.ForYou()
	if err != nil {
		t.Fatal(err)
	}
	bad := regexp.MustCompile(`/|\bT\d+|[0-9a-f]{7}|npx|wrangler|<@`)
	for _, it := range append(items, forYouItem("comment", "7", 10900, "a67", "", NeedQuestion, nil), forYouItem("proposal", "11", 0, "a67", "", NeedProposal, nil)) {
		if n := notice(t, e, it); n == nil || bad.MatchString(n["body"].(string)) {
			t.Errorf("%v: %v", it, n)
		}
	}
}
