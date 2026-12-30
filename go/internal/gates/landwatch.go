package gates

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/gitrun"
	"github.com/handline/handline/go/taskboard/landok"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// The land watch: what reached the default branch of a gated workspace's repo past land.check (a script's push, --no-verify, another
// tool, a daemon that did not answer) is read after the fact. Each stretch with screen work no OK was given for is told to the founder
// once, and the tasks it belongs to that are done go back to their assignees.

// LandWatchEveryS is how often a gated repo's default branch is fetched and read.
const LandWatchEveryS = 300

// landWatchKey is the meta row keeping the commit of origin's default branch a repo was last read at, by the repo's common git folder.
const landWatchKey = "land_watch:"

// LandedReason is the founder notice's reason.
const LandedReason = "landed_without_ok"

// watchLanded reads each gated repo due a look.
func (s *Sweep) watchLanded(ctx context.Context, now int64) {
	repos, err := gatedRepos(s.DB, s.Home)
	if err != nil {
		s.logf("  land watch: %v", err)
		return
	}
	if s.landLooked == nil {
		s.landLooked = map[string]int64{}
	}
	for common, repo := range repos {
		if ctx.Err() != nil {
			return
		}
		if now-s.landLooked[common] < LandWatchEveryS {
			continue
		}
		s.landLooked[common] = now
		if err := s.watchRepo(common, repo, now); err != nil {
			s.logf("  land watch %s: %v", repo, err)
		}
	}
}

// gatedRepos are the roster folders of the agents of every workspace whose land_check runs landok.Command, one per repository (by its
// common git folder).
func gatedRepos(q db.Q, home string) (map[string]string, error) {
	rows, err := q.Query("SELECT id, workspace FROM agents WHERE workspace IS NOT NULL")
	if err != nil {
		return nil, err
	}
	type seat struct{ id, ws int64 }
	var seats []seat
	for rows.Next() {
		var a seat
		if err := rows.Scan(&a.id, &a.ws); err != nil {
			rows.Close()
			return nil, err
		}
		seats = append(seats, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	gated := map[int64]bool{}
	out := map[string]string{}
	roster := team.NewRoster(home)
	for _, a := range seats {
		on, seen := gated[a.ws]
		if !seen {
			rules, err := team.KeptRules(q, a.ws)
			if err != nil {
				return nil, err
			}
			on = landok.Gated(rules)
			gated[a.ws] = on
		}
		if !on {
			continue
		}
		repo, err := roster.ReadRepo(fmt.Sprintf("a%d", a.id))
		if err != nil || repo == "" {
			continue
		}
		common := strings.TrimSpace(gitrun.Run(repo, "rev-parse", "--path-format=absolute", "--git-common-dir").Stdout)
		if _, have := out[common]; common != "" && !have {
			out[common] = repo
		}
	}
	return out, nil
}

// landFail is how many looks in a row failed to read the stretch up to tip.
type landFail struct {
	tip string
	n   int
}

// landFailsMax is how many looks in a row may fail to read the same new stretch before it is passed over (and logged), so one stretch
// git cannot read does not hide every later landing.
const landFailsMax = 3

// watchRepo fetches repo's default branch and reports what landed on it since the last look, from where the two meet when the branch
// was rewritten. The first look only marks where it is. The reports and the new mark are one write.
func (s *Sweep) watchRepo(common, repo string, now int64) error {
	fetch := s.Fetch
	if fetch == nil {
		fetch = func(repo string) error { return FetchBase(repo) }
	}
	if err := fetch(repo); err != nil && !errors.Is(err, ErrTransport) {
		return err
	}
	b := gitrun.BaseOf(repo)
	if !strings.HasPrefix(b.Ref(), "origin/") {
		return nil
	}
	tip := strings.TrimSpace(gitrun.Run(repo, "rev-parse", "--verify", "--quiet", b.FullRef()+"^{commit}").Stdout)
	seen, had, err := db.Meta(s.DB, landWatchKey+common)
	if err != nil || tip == "" || seen == tip {
		return err
	}
	var found []landok.Unapproved
	if had {
		base := strings.TrimSpace(gitrun.Run(repo, "merge-base", seen, tip).Stdout)
		if base == "" {
			base = seen // an unknown mark: read as git does, all of tip not reachable from it
		}
		if found, err = landok.Find(s.DB, repo, base, tip); err != nil {
			if s.landFails == nil {
				s.landFails = map[string]landFail{}
			}
			f := s.landFails[common]
			if f.tip != tip {
				f = landFail{tip: tip}
			}
			f.n++
			if s.landFails[common] = f; f.n < landFailsMax {
				return err
			}
			s.logf("  land watch %s: %s..%s passed over after %d failed reads: %v", repo, short(seen), short(tip), landFailsMax, err)
		}
	}
	delete(s.landFails, common)
	return s.reportLanded(common, tip, found, now)
}

// reportLanded tells the founder of each of found once, sends each done task of it back to its assignee, and marks tip as read.
func (s *Sweep) reportLanded(common, tip string, found []landok.Unapproved, now int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var told []db.Notice
	var freed []string
	var lines []string
	for _, u := range found {
		line := "Landed with no OK: " + u.Line()
		var reopened []string
		for _, tid := range u.Tasks {
			t, err := db.GetTask(tx, tid)
			if err != nil {
				return err
			}
			if t == nil || t.DoneEvidence.String == "" {
				continue
			}
			_, notes, err := taskwrites.Reopen(tx, s.Home, db.Gate, tid, line, &freed)
			if err != nil {
				return err
			}
			told = append(told, notes...)
			reopened = append(reopened, fmt.Sprintf("T%d", tid))
		}
		if len(reopened) > 0 {
			line += "; reopened " + strings.Join(reopened, ", ")
		}
		// keyed by the commit, not the task: a task's own notice slot keeps what it says
		if err := db.NoteFounderNotice(tx, db.FounderNotice{Agent: db.Gate, Reason: LandedReason + ":" + u.To.SHA, Text: line, At: now}); err != nil {
			return err
		}
		lines = append(lines, line)
	}
	if err := db.SetMeta(tx, landWatchKey+common, tip); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	if s.Tell != nil && len(told) > 0 {
		s.Tell.Notified(told)
	}
	if s.Tell != nil && len(freed) > 0 {
		s.Tell.Edited(taskwrites.Edited{By: db.Gate, Freed: freed})
	}
	for _, l := range lines {
		s.logf("  land watch: %s", l)
	}
	return nil
}
