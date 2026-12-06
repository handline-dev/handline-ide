package proposalwrites

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/addr"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/adminwrites"
	"github.com/handline/handline/go/internal/prefs"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/internal/worktreeprune"
	"github.com/handline/handline/go/kit/names"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
	"github.com/handline/handline/go/kit/timefmt"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/scheduler/cronspec"
	"github.com/handline/handline/go/taskboard/taskwrites"
)

// The appliers: what approving each kind of change does.

func (e *Env) roster() *team.Roster { return team.NewRoster(e.Home) }

// rosterIn is the roster on the step's transaction, which every write of the proposal is part of.
func (e *Env) rosterIn(p step) *team.Roster { return team.NewRosterOn(p.tx, e.Home) }

func strPtr(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func (e *Env) register(name string, p step, repo, role string) error {
	_, err := e.rosterIn(p).Register(name, team.RegisterOpts{Role: role, Repo: repo, By: p.str("requested_by"), Approver: actor.OwnerKey,
		Model: strPtr(p.str("model")), Effort: strPtr(p.str("effort")),
		Vendor: strPtr(p.str("vendor")), Account: strPtr(team.PinFor(e.Home, p.str("vendor")))})
	return err
}

// ensureRepo is what the terminal host says of a repo: tmux knows a folder with a .git and otherwise says how to make it one.
func ensureRepo(path string) string {
	if strings.HasPrefix(path, "~") {
		if home, err := os.UserHomeDir(); err == nil {
			path = filepath.Join(home, path[1:])
		}
	}
	if r, err := filepath.EvalSymlinks(path); err == nil {
		path = r
	} else if a, err := filepath.Abs(path); err == nil {
		path = a
	}
	if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
		return path + " is a git repository"
	}
	if top := enclosingRepo(path); top != "" && top != path && trackedIn(top, path) {
		return fmt.Sprintf("%s is part of the git repository %s, not its top folder, so it cannot be a repo: set `repo:` to %s", path, top, top)
	}
	return path + " is not a git repository: run `git init` there"
}

func enclosingRepo(path string) string {
	here := path
	for {
		if _, err := os.Stat(filepath.Join(here, ".git")); err == nil {
			return here
		}
		up := filepath.Dir(here)
		if up == here {
			return ""
		}
		here = up
	}
}

func trackedIn(top, path string) bool {
	rel, err := filepath.Rel(top, path)
	if err != nil {
		return false
	}
	out, err := exec.Command("git", "-C", top, "ls-files", "--", rel).Output()
	return err == nil && strings.TrimSpace(string(out)) != ""
}

func registerRepo(repo string) string {
	if repo == "" {
		return ""
	}
	return " " + ensureRepo(repo) + "."
}

func (e *Env) doAdd(p step) (bool, string, error) {
	name := p.str("agent")
	if why := applyRepoProblem(p.str("repo")); why != "" {
		return false, why, nil
	}
	if ws, _, _ := strings.Cut(name, "/"); p.str("team") != "" && p.str("team") != ws {
		return false, fmt.Sprintf("%s would be in workspace %s, not %s: an agent's workspace is the first part of its name", name, ws, p.str("team")), nil
	}
	if err := e.register(name, p, p.str("repo"), p.str("why")); err != nil {
		return false, "", err
	}
	repo := p.str("repo")
	p.later(func() string { return registerRepo(repo) })
	teamWord := ""
	if t := p.str("team"); t != "" {
		teamWord = ", team " + t
	}
	return true, fmt.Sprintf("%s is an agent%s.", name, teamWord), nil
}

func (e *Env) doTeam(p step) (bool, string, error) {
	name, members := p.str("agent"), p.members()
	everyone := append([]string{name}, members...)
	for _, n := range members {
		if why := applyRepoProblem(p.str("repo." + n)); why != "" {
			return false, why, nil
		}
	}
	if why := applyRepoProblem(p.str("repo")); why != "" {
		return false, why, nil
	}
	if ok, said, err := teamThere(p, name, members); err != nil || said != "" {
		return ok, said, err
	}
	role := p.str("why") // the role text the new agents start from
	seen := map[string]bool{}
	var repos []string
	for _, n := range everyone {
		repo, who := p.str("repo."+n), n
		if n == name {
			repo, who = p.str("repo"), name+"/"+names.Lead // the workspace's first agent, its lead
		}
		if err := e.register(who, p, repo, role); err != nil {
			return false, "", err
		}
		if repo != "" && !seen[repo] {
			seen[repo] = true
			repos = append(repos, repo)
		}
	}
	slices.Sort(repos)
	for _, r := range repos {
		r := r
		p.later(func() string { return registerRepo(r) })
	}
	return true, fmt.Sprintf("team %s: %s are agents.", name, strings.Join(everyone, ", ")), nil
}

// teamThere answers a team whose workspace exists already (made since it was proposed): with its lead and every member in it the
// approve is done with nothing to change, else it is refused, as registering would change agents nobody approved changing. said is ""
// when there is no such workspace.
func teamThere(p step, name string, members []string) (ok bool, said string, err error) {
	var lead sql.NullInt64
	switch err := p.tx.QueryRowContext(context.Background(), "SELECT lead FROM workspaces WHERE name = ?", name).Scan(&lead); {
	case errors.Is(err, sql.ErrNoRows):
		return false, "", nil
	case err != nil:
		return false, "", err
	}
	if !lead.Valid {
		return false, fmt.Sprintf("workspace %s already exists without a lead: propose adding to it instead", name), nil
	}
	for _, n := range members {
		k, err := paths.AgentKeyIn(p.tx, n)
		if err != nil {
			return false, "", err
		}
		if k == "" {
			return false, fmt.Sprintf("workspace %s already exists without %s: propose adding to it instead", name, n), nil
		}
	}
	return true, fmt.Sprintf("team %s already exists with %s: nothing was changed.", name, strings.Join(members, ", ")), nil
}

func (e *Env) doRetire(p step) (bool, string, error) {
	name := p.str("agent")
	key, err := paths.AgentKeyIn(p.tx, name)
	if err != nil {
		return false, "", err
	}
	label := name // what the answer and the archive folder call it: workspace/name, read before its row goes
	if key != "" {
		if label, err = nameOf(p.tx, key); err != nil {
			return false, "", err
		}
		name = key
	}
	// Its worktrees go first: one that cannot go keeps the agent, so no worktree is left behind with nobody's name on it.
	mine, err := worktreeprune.Of(p.tx, name)
	if err != nil {
		return false, "", err
	}
	plans, refused, err := worktreeprune.Leaving(p.tx, name, mine, p.str("worktree")) // worktree: the founder's answer for one that holds work
	if err != nil || refused != "" {
		return false, refused, err
	}
	cleared, refused := e.clear(name, plans)
	if refused != "" {
		return false, refused, nil
	}
	dest, refused, err := e.removeAgent(p, name, label)
	if err != nil || refused != "" {
		return false, refused + cleared, err
	}
	return true, fmt.Sprintf("%s is retired; its folder is at %s. %s", label, dest, cleared), nil
}

// removeAgent is an agent's rows going, once its worktrees are cleared: its turns go back to the agents below them, its row, scheduling
// row and settings go, and its folder is archived as label (the step's id telling two of a day apart). name is its key. refused is the roster's
// refusal, with nothing changed.
func (e *Env) removeAgent(p step, name, label string) (dest, refused string, err error) {
	tx, uniq := p.tx, p.id()
	seats, err := team.TempsOf(tx, name)
	if err != nil {
		return "", "", err
	}
	var busy []string
	for _, s := range seats {
		if at, err := team.HiredFor(tx, s); err != nil {
			return "", "", err
		} else if at != 0 {
			busy = append(busy, fmt.Sprintf("%s on T%d", s, at))
		}
	}
	if len(busy) > 0 {
		return "", fmt.Sprintf("%s has seats at work (%s): it can go once their tasks are over.", addr.Ref(name), strings.Join(busy, ", ")), nil
	}
	for _, s := range seats { // its idle seats go with it
		seatLabel, err := nameOf(tx, s)
		if err != nil {
			return "", "", err
		}
		if _, refused, err := e.removeAgent(p, s, seatLabel); err != nil || refused != "" {
			return "", refused, err
		}
	}
	var tell taskwrites.Teller // its turns go back to the agents below them; with nobody to tell they just go
	if e.Say != nil {
		tell = e.Say
	}
	if _, err := taskwrites.RetireTurns(tx, e.Home, tell, name); err != nil {
		return "", "", err
	}
	if err := team.NewRosterOn(tx, e.Home).Remove(name); err != nil {
		if team.IsRefusal(err) {
			return "", err.Error(), nil
		}
		return "", "", err
	}
	// The scheduling row goes with it. Its requests and events stay - they are the record of work that was done.
	if _, err := tx.Exec("DELETE FROM agent_state WHERE agent = ?", name); err != nil {
		return "", "", err
	}
	if _, err := tx.Exec("DELETE FROM account_switch WHERE agent = ?", name); err != nil {
		return "", "", err
	}
	if err := prefs.Forget(tx, name); err != nil {
		return "", "", err
	}
	src := paths.AgentDir(e.Home, name) // name is its key: Remove refused a name with no row
	dest = filepath.Join(e.Home, "agents", "archive", time.Now().Format("2006-01-02")+"-"+strings.ReplaceAll(label, "/", "-"))
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return "", "", err
	}
	if _, err := os.Stat(src); err == nil {
		if _, err := os.Stat(dest); err == nil {
			dest += "-" + uniq
		}
		if err := os.Rename(src, dest); err != nil {
			return "", "", err
		}
	}
	if e.Gone != nil {
		p.later(func() string { e.Gone(name); return "" })
	}
	if err := paths.RemoveCacheDir(e.Home, name); err != nil { // the folder is archived already: a cache left behind does not undo that
		e.logf("  %s: its build caches were not removed: %v", name, err)
	}
	return dest, "", nil
}

// doRename gives an identity another name. Its folder and rows are by key, so they stay as they are. Not while it is running.
func (e *Env) doRename(p step) (bool, string, error) {
	old, new := p.str("agent"), p.str("to") // old: the agent's key or a word that names it; new: the name it takes in its workspace
	was, err := paths.AgentKeyIn(p.tx, old)
	if err != nil {
		return false, "", err
	}
	if was == "" {
		return false, fmt.Sprintf("%s is not an agent", old), nil
	}
	ws, current, err := paths.AgentNamed(p.tx, was)
	if err != nil {
		return false, "", err
	}
	label := ws + "/" + current // what the answers call it: its name before the rename
	if current == new {
		return true, fmt.Sprintf("%s was renamed to %s already", label, new), nil // approved again after it took effect: settled, not a failure
	}
	if e.Live == nil {
		return false, fmt.Sprintf("could not confirm whether %s has a session running just now - try again in a moment.", label), nil
	}
	live, ok := e.Live()
	if !ok {
		return false, fmt.Sprintf("could not confirm whether %s has a session running just now - try again in a moment.", label), nil
	}
	if live[was] {
		return false, fmt.Sprintf("%s has a session running. Close it first (Close in its menu in the app) - an identity cannot change under a running session.", label), nil
	}
	if err := e.rosterIn(p).Rename(was, new); err != nil {
		if team.IsRefusal(err) {
			return false, err.Error(), nil
		}
		return false, "", err
	}
	// Every row names the agent by its key, which a rename keeps: only its own row changes.
	return true, fmt.Sprintf("%s is now %s.", label, new), nil
}

// nameOf is the agent whose key is key as workspace/name, read through q; key itself when no agent has it.
func nameOf(q *sql.Tx, key string) (string, error) {
	ws, name, err := paths.AgentNamed(q, key)
	if err != nil || name == "" {
		return key, err
	}
	return ws + "/" + name, nil
}

// ---------------------------------------------------------------- settings, context, schedule, global

// idleClose is the idle close time of an agent, in the minutes the settings form takes.
type idleClose struct {
	e *Env
	r *team.Roster // the roster it writes through: a step's transaction, inside one
}

func parseIdle(text string) (int64, bool, error) {
	text = strings.TrimSpace(text)
	if text == "" {
		return 0, false, nil
	}
	n, err := strconv.ParseInt(text, 10, 64)
	if err != nil || n < 0 || strings.ContainsAny(text, "+- ") {
		return 0, false, fmt.Errorf("the idle close time is a whole number of minutes, 0 for never")
	}
	return n * 60, true, nil
}

func (idleClose) Parse(text string) error {
	_, _, err := parseIdle(text)
	return err
}

func (c idleClose) Set(text, agent string) (bool, string) {
	seconds, given, err := parseIdle(text)
	if err != nil {
		return false, err.Error()
	}
	var value any
	if given {
		value = seconds
	}
	if err := c.r.SetKeys(agent, []yamlcompat.Pair{{Key: "park_timeout_s", Val: value}}); err != nil {
		return false, err.Error()
	}
	switch {
	case !given:
		return true, agent + ": idle close follows the global time"
	case seconds == 0:
		return true, "idle close never"
	}
	return true, fmt.Sprintf("idle close %d min", (seconds+59)/60)
}

func idleMinutes(seconds int64) string { return strconv.FormatInt((seconds+59)/60, 10) }

// doSettings writes exactly the settings that were proposed, through the register path.
func (e *Env) doSettings(p step) (bool, string, error) {
	agent := p.str("agent")
	changes, problem := e.rosterIn(p).ChangesFor(e.DB, agent, p.sets(), "", idleMinutes)
	if len(changes) == 0 && !strings.HasPrefix(problem, team.Nothing) {
		return false, problem, nil
	}
	if why := p.notAsShown(changes); why != "" {
		return false, why, nil
	}
	if len(changes) == 0 {
		return true, agent + "'s settings were already so", nil
	}
	r := e.rosterIn(p)
	ok, said := r.SaveSettings(agent, changes, idleClose{e, r})
	if ok { // the restart that applies it names the proposer
		key, err := paths.AgentKeyIn(p.tx, agent)
		if err == nil && key != "" {
			err = db.SetMeta(p.tx, db.SettingsByMeta(key), p.str("requested_by"))
		}
		for _, c := range changes {
			if err == nil && key != "" {
				err = settingsreg.Record(p.tx, settingsreg.Agent, key, c.Field, p.str("requested_by"), time.Now().Unix())
			}
		}
		if err != nil {
			return false, "", err
		}
	}
	return ok, said, nil
}

// notAsShown is why the settings now are not what the card read as old (its was.* lines), or "": the draft is a file any agent may write.
func (p step) notAsShown(changes []team.Change) string {
	for _, kv := range p.setPairs() {
		k := kv[0]
		i := slices.IndexFunc(changes, func(c team.Change) bool { return c.Field == k })
		if i < 0 || !p.has("was."+k) || p.str("was."+k) != changes[i].Old {
			return k + " is not now as the proposal shows it: raise it again"
		}
	}
	return ""
}

func contextProblem(texts [][2]string) string {
	if len(texts) == 0 {
		return "name role, base or rules, with the whole new text"
	}
	for _, t := range texts {
		fn, text := t[0], t[1]
		switch {
		case !slices.Contains(team.InstructionParts, fn):
			return fmt.Sprintf("only role, base and rules can be changed this way, not %s", quote(fn))
		case strings.TrimSpace(text) == "" && fn != "rules": // a team may have no rules
			return fn + " cannot be empty"
		case textsafe.HasUnsafe(strings.NewReplacer("\t", "", "\n", "").Replace(text)):
			return fn + " carries a control character"
		}
	}
	return ""
}

// doContext keeps exactly the texts that were proposed as new versions, by the proposer with the founder's OK.
func (e *Env) doContext(p step) (bool, string, error) {
	var texts [][2]string
	for _, kv := range p.setPairs() {
		var text string
		if err := json.Unmarshal([]byte(kv[1]), &text); err != nil {
			return false, fmt.Sprintf("%s is not text", kv[0]), nil
		}
		texts = append(texts, [2]string{kv[0], text})
	}
	if problem := contextProblem(texts); problem != "" {
		return false, problem, nil
	}
	agent := p.str("agent")
	key, err := paths.AgentKeyIn(p.tx, agent) // through the proposal's transaction, which may have added it
	if err != nil {
		return false, "", err
	}
	if key == "" {
		return false, agent + " is not an agent", nil
	}
	names := make([]string, len(texts))
	for i, t := range texts {
		// The proposer wrote it and the founder OK'd it: only the founder decides a proposal (decide).
		owner, err := db.InstructionOwner(p.tx, key, t[0])
		if err != nil {
			return false, "", err
		}
		if _, err := db.SetInstruction(p.tx, owner, t[0], t[1], p.str("requested_by"), actor.OwnerKey, time.Now().Unix()); err != nil {
			return false, "", err
		}
		names[i] = t[0]
	}
	return true, fmt.Sprintf("%s: %s replaced, from its next launch", addr.Ref(agent), strings.Join(names, ", ")), nil
}

// doSchedule makes exactly the schedule change that was proposed.
func (e *Env) doSchedule(p step) (bool, string, error) {
	agent, st := p.str("agent"), p.sets()
	have, err := cronspec.Load(e.Home, agent)
	if err != nil {
		if bad, isBad := err.(*cronspec.ScheduleError); isBad {
			return false, bad.Msg, nil
		}
		return false, "", err
	}
	write := func(items []cronspec.Schedule) (bool, string, error) {
		next, err := cronspec.ParseSchedules(items)
		if err != nil {
			return false, err.Error(), nil
		}
		if err := adminwrites.WriteSchedules(e.rosterIn(p), agent, next); err != nil {
			return false, "", err
		}
		return true, fmt.Sprintf("%s's schedules: %s done", addr.Ref(agent), st["action"]), nil
	}
	if st["action"] == "add" {
		return write(append(have, cronspec.Schedule{Cron: st["cron"], Message: st["message"]}))
	}
	index := -1
	for i, it := range have {
		if cronspec.SID(it) == st["sid"] {
			index = i
			break
		}
	}
	if index < 0 {
		return false, fmt.Sprintf("%s's schedule '%s' is no longer there as it was shown; nothing changed", addr.Ref(agent), st["message_was"]), nil
	}
	if st["action"] == "edit" {
		have[index] = cronspec.Schedule{Cron: st["cron"], Message: st["message"]}
		return write(have)
	}
	rest := append(append([]cronspec.Schedule(nil), have[:index]...), have[index+1:]...)
	if len(rest) > 0 {
		if err := adminwrites.WriteSchedules(e.rosterIn(p), agent, rest); err != nil {
			return false, "", err
		}
	} else if err := adminwrites.WriteSchedules(e.rosterIn(p), agent, nil); err != nil {
		return false, "", err
	}
	return true, fmt.Sprintf("%s's schedules: %s done", addr.Ref(agent), st["action"]), nil
}

// doGlobal sets one global switch.
func (e *Env) doGlobal(p step) (bool, string, error) {
	switchName, value := p.str("agent"), p.sets()["value"]
	var set func(get func(string) any, set func(string, any))
	switch switchName {
	case "idle-timeout":
		n := int64(0)
		if value != "never" {
			v, err := strconv.ParseInt(value, 10, 64)
			if err != nil || v < 0 || strings.ContainsAny(value, "+- ") {
				return false, switchName + " takes a number of seconds, or never", nil
			}
			n = v
		}
		set = func(_ func(string) any, put func(string, any)) { put("park_timeout_s", n) }
	case "notice-digest":
		n, err := timefmt.ParseSpan(value)
		if err != nil || n <= 0 {
			return false, switchName + " takes a positive span", nil
		}
		set = func(_ func(string) any, put func(string, any)) { put("notice_digest_s", n) }
	case "ignore-cache-expiry", "dev-mode":
		if value != "on" && value != "off" {
			return false, switchName + " takes on or off", nil
		}
		on := value == "on"
		key := map[string]string{"ignore-cache-expiry": "ignore_cache_expiry", "dev-mode": "dev_mode"}[switchName]
		set = func(_ func(string) any, put func(string, any)) {
			switch {
			case switchName == "ignore-cache-expiry" && !on:
				put(key, nil)
			default:
				put(key, on)
			}
		}
	default:
		return false, switchName + " is not a global switch", nil
	}
	if err := adminwrites.EditConfig(e.Home, set); err != nil {
		return false, "", err
	}
	return true, fmt.Sprintf("%s set to %s", switchName, value), nil
}

// quote is s in single quotes, or Go-quoted when it holds a quote, backslash or line break, as a refusal quotes a name.
func quote(s string) string {
	if strings.ContainsAny(s, "'\\\n\r\t") {
		return fmt.Sprintf("%q", s)
	}
	return "'" + s + "'"
}
