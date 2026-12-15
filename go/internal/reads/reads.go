// Package reads serves the daemon's read methods from the daemon's sqlite database:
// daemon.status, agents.list, agent.get, agent.timeline, tasks.list, task.get and inbox.list. Nothing here writes.
// A test builds a database with the migrations' schema and holds the answers to it.
package reads

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
	"time"
	"unicode"

	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/internal/termchan"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/paths"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/protocol/rpc"
	"github.com/handline/handline/go/scheduler/procload"
	"github.com/handline/handline/go/scheduler/sysres"
	"github.com/handline/handline/go/taskboard/watch"
)

const (
	defaultLimit = 50
	maxLimit     = 200
)

// Env is what the methods read: the open database, the handline home, when this daemon started.
type Env struct {
	// AgentAway is why agent's work cannot go on while its machine cannot run it, in words of that machine ("MacBook Air is offline
	// since 00:54"), "" when nothing does; nil is never.
	AgentAway func(agent string) string
	DB        *sql.DB
	Home      string
	Started   time.Time
	Sha       string
	Schema    int
	// Context is the model id and the context figures of an agent on an account, as the usage reads give them: the status file's percent,
	// tokens used (nil when unknown or stale) and the limit tokens are judged against (0 when unknown). agent.strip leaves them null then.
	Context func(agent, account string) (model string, pct *int, used *int64, limit int)
	// Login is an account's latest web login, nil for none; nil is no logins.
	Login func(account string) *weblogin.Login
	// Delivery is what the supervisor knows of why a queued line waits; nil leaves out the reasons that need it.
	Delivery Delivery
	// LoginState is whether an account has credentials, known false when this process cannot tell; nil asks the machine
	// (team.Accounts).
	LoginState func(account string) (loggedIn, known bool)
	// Issues is the two newest open issues of the GitHub repo of a git folder, as {number, title}; nil asks gh.
	Issues func(ctx context.Context, dir string) ([]any, error)
	// Resources is the latest measure of what the machine and each agent use (procload.Tracker.Resources); nil serves none.
	Resources func() map[string]any
	// Load is the latest sample of every process and whose it is (procload.Tracker.View); LoadSeries is each agent's minutes since a time.
	// nil serves none.
	Load       func() (procload.View, bool)
	LoadSeries func(from int64) (map[string][]procload.Point, error)
	// Machine is the latest measure of the machine alone (procload.Tracker.LatestMachine), for whether new starts are held; nil says none.
	Machine func() *sysres.Machine
	// NodeOnline is whether a machine of this master is online (nodes.Registry.Online); nil has only the master's own online.
	NodeOnline func(node string) bool
	// NodeCopy is how far a runner's copy of the board is (nodes.Registry.CopyOf), nil for one that keeps none; nil shows none.
	NodeCopy func(node string) any
	// NodeHeard is a runner's newest heartbeat's battery and Handline version (nodes.Registry.Heard); ok false before its first since the
	// master started, and nil shows none.
	NodeHeard func(node string) (battery bool, version string, ok bool)
	// NodeBusy is a machine's busy share over the last hour, in percent of the whole machine; ok false when nothing was read in it.
	NodeBusy func(node string) (pct float64, ok bool)
	// NodeFullMinutes is how many minutes of the last hour a machine was at or over pct busy, in percent of the whole machine.
	NodeFullMinutes func(node string, pct float64) int
	// MoveOffer is whether the Move offer is on (the move_offer setting).
	MoveOffer func() bool
	// NodeMem is an online machine's memory in use now, in percent; nil when offline or not measured, and nil shows none.
	NodeMem func(node string) *int
	// NodeUpdating is whether a cluster update under way waits for a machine; nil says none does.
	NodeUpdating func(node string) bool
	// NodeUpdatePct is how much of a machine's update download is done, 0 to 100, as its Mac app tells it; nil when it told none.
	NodeUpdatePct func(node string) *int
	// ClusterUpdate is node.status's update: the cluster update under way or the last that gave up, nil for none; nil shows none.
	ClusterUpdate func() any
	// NodeApp is the Mac app around a runner (a cluster engine's), as its newest heartbeat says (version, and ready when a newer one is
	// downloaded), nil for none; nil shows none.
	NodeApp func(node string) any
	// NodeNewest is the newest Handline version known in the cluster when newer than the master's build, "" otherwise; nil knows none.
	NodeNewest func() string
	// MacApps is a device's Mac app as it reported itself (the update channel it uses and its build's own), false when none is open
	// there; nil knows none.
	MacApps func(node string) (settingsreg.MacApp, bool)
	// NodeLoggedIn is, by account, the runners whose newest heartbeat names it logged in (nodes.Registry.LoggedIn); nil names none.
	NodeLoggedIn func() map[string][]string
	// NodeBlockers is what stops a machine taking work (nodes.Registry.Blockers), given the agent CLIs the roster runs; nil shows none.
	NodeBlockers func(node string, clis []string) any
	// MachineBusy is why this machine holds new starts at its CPU limit now (placement.Placer.Busy), "" when it does not; nil holds none.
	MachineBusy func() string
	// Tools is the tools (vendors) agent may move to, each with an account it may run on (lifecycle.Launcher.UsableTools); nil offers
	// every tool.
	Tools func(agent string) []string
	// AgentMachine is the node id of the machine agent's sessions open on (placement.Placer.Machine); nil names none.
	AgentMachine func(agent string) string
	// NodeLacks is why an agent cannot start on a machine now (placement.Placer.Lacks), "" when it can; nil shows none.
	NodeLacks func(agent, node string) string
	// Headless is whether agent's terminal runs its session under a Chat holder now (term.Term.Headless), for AgentView.session_mode_now;
	// nil leaves that field out.
	Headless func(agent, handle string) bool
	// Claude is the claude binary agents are run with, for DaemonStatus.missing_tools; empty when the daemon runs no agent side.
	Claude string
	// Installs is each tool's install window tools.install keeps, by its tool (termchan.Env.Installs); nil shows none.
	Installs func() map[string]termchan.ToolInstall
	// HealthClock keeps since when DaemonStatus.health has had its level, shared by every server of the daemon; nil is since the start.
	HealthClock *HealthClock
	// KeepAwake is whether the daemon holds the sleep lock now, and since when (DaemonStatus.keep_awake); nil reads as not held.
	KeepAwake func() (bool, time.Time)
	// AccountWall is when an account's work stops and starts again, for a task's expected start and end: blockedUntil, the reset that
	// lifts the limit it is at now (0 when it is not); runsOutAt, when it reaches a limit at the current burn (0 when it does not or
	// is not known); resetsAt, when that limit lifts. nil reads the usage files.
	AccountWall func(account string, now int64) (blockedUntil, runsOutAt, resetsAt int64)
	// GitHub and GitLab read a pull request for worktrees.list and task.pr; nil is the daemon's own reader (the vendor a gate reads
	// through), so one read of a pull request serves them all.
	GitHub *watch.GitHub
	GitLab *watch.GitLab
	// Person is whose requests, asks and turns the reads are: the calling person (asCaller); "" is the owner.
	Person string
	// Views, when set, keeps the agents' view fields between reads (ViewCache); every Env of one daemon shares one.
	Views *ViewCache
	// Early, when set, keeps the weeks that reset early between reads; every Env of one daemon shares one.
	Early   *EarlyResets
	samples *usage.SampleCache // the outlook's usage_samples, held between reads
	once    *readOnce          // what one answer reads more than once (oneAnswer)
}

// readOnce keeps, for one answer, the parts its pieces each read: the founder's warnings, the proposals and the temps' talk.
type readOnce struct {
	warnings  []founderWarning
	warned    bool
	proposals []proposal
	proposed  bool
	temps     *tempTalk
}

// oneAnswer is e for the reads of one answer: a part two of its pieces read is read once.
func (e *Env) oneAnswer() *Env {
	f := *e
	f.once = &readOnce{}
	return &f
}

// person is whose the reads are: Person, else the install's owner.
func (e *Env) person() string {
	if e.Person != "" {
		return e.Person
	}
	if e.DB != nil {
		if k, err := actor.Owner(e.DB); err == nil {
			return k
		}
	}
	return actor.OwnerKey
}

// For is e reading for person.
func (e *Env) For(person string) *Env {
	f := *e
	f.Person = person
	return &f
}

// asCaller serves h for the calling person: a person or a device's person; anyone else reads as the owner.
func (e *Env) asCaller(h func(*Env, *rpc.Conn, map[string]any) (any, error)) func(*rpc.Conn, map[string]any) (any, error) {
	return func(c *rpc.Conn, p map[string]any) (any, error) {
		who := ""
		if actor.IsPerson(c.Caller.Key) {
			who = c.Caller.Key
		}
		return h(e.For(who), c, p)
	}
}

// Register adds the read methods to the server's table. Each is a Read, so a slow one does not hold up a connection's next calls.
func Register(s *rpc.Server, env Env) {
	e := &env
	e.samples = &usage.SampleCache{}
	s.Register("load.get", rpc.Method{Handler: e.loadGet, Read: true})
	s.Register("daemon.status", rpc.Method{Handler: e.status, Read: true})
	s.Register("agents.list", rpc.Method{Handler: e.asCaller((*Env).agentsList), Read: true})
	s.Register("agent.get", rpc.Method{Handler: e.asCaller((*Env).agentGet), Read: true})
	s.Register("agent.strip", rpc.Method{Handler: e.agentStrip, Read: true})
	s.Register("agent.timeline", rpc.Method{Handler: e.agentTimeline, Read: true})
	s.Register("tasks.list", rpc.Method{Handler: e.asCaller((*Env).tasksList), Read: true})
	s.Register("requests.pending", rpc.Method{Handler: e.asCaller((*Env).requestsPending), Read: true})
	s.Register("requests.view", rpc.Method{Handler: e.asCaller((*Env).requestsView), Read: true})
	s.Register("task.get", rpc.Method{Handler: e.asCaller((*Env).taskGet), Read: true})
	s.Register("task.board", rpc.Method{Handler: e.asCaller((*Env).taskBoard), Read: true})
	s.Register("task.history", rpc.Method{Handler: e.taskHistory, Read: true})
	s.Register("task.time", rpc.Method{Handler: e.taskTime, Read: true})
	s.Register("task.changes", rpc.Method{Handler: e.taskChanges, Read: true})
	s.Register("task.pr", rpc.Method{Handler: e.taskPR, Read: true})
	s.Register("events.feed", rpc.Method{Handler: e.eventsFeed, Read: true})
	s.Register("prompt.list", rpc.Method{Handler: e.promptList, Read: true, Session: true})
	s.Register("settings.get", rpc.Method{Verbatim: true, Handler: e.settingsGet, Read: true})
	s.Register("settings.list", rpc.Method{Handler: e.settingsList, Read: true})
	s.Register("spend.week", rpc.Method{Handler: e.spendWeek, Read: true})
	s.Register("report.day", rpc.Method{Handler: e.reportDay, Read: true})
	s.Register("report.numbers", rpc.Method{Handler: e.reportNumbers, Read: true})
	s.Register("inbox.get", rpc.Method{Handler: e.inboxGet, Waits: true})
	s.Register("request.read", rpc.Method{Handler: e.requestRead, Waits: true})
	s.Register("chat.messages", rpc.Method{Handler: e.chatMessages, Read: true})
	s.Register("chat.transcript", rpc.Method{Verbatim: true, Handler: e.chatTranscript, Read: true})
	s.Register("chat.page", rpc.Method{Verbatim: true, Handler: e.chatPage, Read: true})
	s.Register("chat.locate", rpc.Method{Handler: e.chatLocate, Read: true})
	s.Register("chat.step", rpc.Method{Handler: e.chatStep, Read: true})
	s.Register("chat.search", rpc.Method{Handler: e.chatSearch, Read: true})
	s.Register("search", rpc.Method{Handler: e.search, Read: true})
	s.Register("proposal.list", rpc.Method{Handler: e.proposalList, Read: true})
	s.Register("repos.list", rpc.Method{Handler: e.reposList, Read: true})
	s.Register("repos.recent", rpc.Method{Handler: e.reposRecent, Read: true})
	s.Register("repo.facts", rpc.Method{Handler: e.repoFacts, Read: true})
	s.Register("worktrees.list", rpc.Method{Handler: e.worktreesList, Read: true})
	s.Register("worktree.diff", rpc.Method{Verbatim: true, Handler: e.worktreeDiff, Read: true})
	s.Register("agent.options", rpc.Method{Handler: e.agentOptions, Read: true})
	s.Register("operation.get", rpc.Method{Handler: e.operationGet, Read: true})
	s.Register("accounts.list", rpc.Method{Handler: e.accountsList, Read: true})
	s.Register("stats.get", rpc.Method{Handler: e.statsGet, Read: true})
	s.Register("stats.outlook", rpc.Method{Handler: e.statsOutlook, Read: true})
	s.Register("stats.retro", rpc.Method{Handler: e.statsRetro, Read: true})
	s.Register("team.get", rpc.Method{Handler: e.teamGet, Read: true})
	s.Register("people.list", rpc.Method{Handler: e.peopleList, Read: true})
	s.Register("workspaces.list", rpc.Method{Handler: e.workspacesList, Read: true})
	s.Register("node.status", rpc.Method{Handler: e.nodeStatus, Read: true})
	s.Register("workspace.rules", rpc.Method{Handler: e.workspaceRules, Read: true})
	s.Register("inbox.list", rpc.Method{Handler: e.inboxList, Waits: true})
	s.Register("inbox.queue", rpc.Method{Handler: e.inboxQueue, Waits: true})
}

// row is one result row by column name.
type row map[string]any

func query(db db.Q, q string, args ...any) ([]row, error) {
	rs, err := db.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rs.Close()
	cols, err := rs.Columns()
	if err != nil {
		return nil, err
	}
	var out []row
	for rs.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rs.Scan(ptrs...); err != nil {
			return nil, err
		}
		r := row{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				vals[i] = string(b)
			}
			r[c] = vals[i]
		}
		out = append(out, r)
	}
	return out, rs.Err()
}

func queryOne(db *sql.DB, q string, args ...any) (row, error) {
	rs, err := query(db, q, args...)
	if err != nil || len(rs) == 0 {
		return nil, err
	}
	return rs[0], nil
}

func (r row) set(k string) bool { return r != nil && r[k] != nil }

func (r row) str(k string) string {
	if v, ok := r[k].(string); ok {
		return v
	}
	return ""
}

// strOrNil is the column as JSON has it: a string, or null.
func (r row) strOrNil(k string) any {
	if v, ok := r[k].(string); ok {
		return v
	}
	return nil
}

func (r row) i(k string) int64 { return num(r[k]) }

// num is a sqlite number as a whole one; 0 for null.
func num(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case float64:
		return int64(n)
	case json.Number:
		i, _ := n.Int64()
		return i
	}
	return 0
}

func (r row) intOrNil(k string) any {
	if r[k] == nil {
		return nil
	}
	return r.i(k)
}

// ts is the spec's Timestamp: whole seconds, UTC; null for a column that is null.
func ts(v any) any {
	switch n := v.(type) {
	case int64:
		return time.Unix(n, 0).UTC().Format("2006-01-02T15:04:05Z")
	case float64:
		return time.Unix(int64(n), 0).UTC().Format("2006-01-02T15:04:05Z")
	}
	return nil
}

// Param readers: a wrong type is a bad_request naming the field.

func badParam(msg, field string) error { return rpc.BadRequestError(msg, field, rpc.InvalidParams) }

func optInt(params map[string]any, key string) (*int64, error) {
	v, has := params[key]
	if !has || v == nil {
		return nil, nil
	}
	n, ok := rpc.AsInt(v)
	if !ok {
		return nil, badParam(key+" is an integer", key)
	}
	return &n, nil
}

func optStr(params map[string]any, key string) (*string, error) {
	v, has := params[key]
	if !has || v == nil {
		return nil, nil
	}
	s, ok := v.(string)
	if !ok {
		return nil, badParam(key+" is a string", key)
	}
	return &s, nil
}

// optTags is a list of tags under key, lowercased as a task's are; nil when absent.
func optTags(params map[string]any, key string) ([]string, error) {
	v, has := params[key]
	if !has || v == nil {
		return nil, nil
	}
	items, ok := v.([]any)
	if !ok {
		return nil, badParam(key+" is a list of tags", key)
	}
	out := make([]string, len(items))
	for i, it := range items {
		s, ok := it.(string)
		if !ok {
			return nil, badParam(key+" is a list of tags", key)
		}
		out[i] = strings.ToLower(strings.TrimSpace(s))
	}
	return out, nil
}

func optBool(params map[string]any, key string) (bool, error) {
	v, has := params[key]
	if !has {
		return false, nil
	}
	b, ok := v.(bool)
	if !ok {
		return false, badParam(key+" is true or false", key)
	}
	return b, nil
}

// pageLimit is limit from 1 to maxLimit, defaultLimit when absent.
func pageLimit(params map[string]any) (int, error) {
	n, err := optInt(params, "limit")
	if err != nil {
		return 0, badParam(fmt.Sprintf("limit is an integer from 1 to %d", maxLimit), "limit")
	}
	if n == nil {
		return defaultLimit, nil
	}
	if *n < 1 || *n > maxLimit {
		return 0, badParam(fmt.Sprintf("limit is an integer from 1 to %d", maxLimit), "limit")
	}
	return int(*n), nil
}

// listAgents is the registered agents.
func (e *Env) listAgents() []string { return paths.ListAgents(e.Home) }

// oneline is a value as one line of printable text.
func oneline(s string) string {
	s = strings.Join(strings.FieldsFunc(s, func(r rune) bool {
		return r == '\n' || r == '\r' || r == '\v' || r == '\f' || r == 0x85 || r == 0x2028 || r == 0x2029
	}), " ")
	return strings.Map(func(r rune) rune {
		if unicode.IsPrint(r) {
			return r
		}
		return ' '
	}, s)
}

// head is s cut to n characters.
func head(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}
	return s
}

func decodeObject(s string) map[string]any {
	d := json.NewDecoder(strings.NewReader(s))
	d.UseNumber()
	var m map[string]any
	if d.Decode(&m) != nil || m == nil {
		return map[string]any{}
	}
	return m
}

// logins is where the accounts are logged in: this machine as the daemon's login check answers it, and the runners.
func (e *Env) logins() team.Logins {
	return team.Logins{Home: e.Home, Here: e.LoginState, Runners: e.NodeLoggedIn}
}

// loginState is an account's login in the cluster (team.Logins.State): one logged in on a runner only is logged in.
func (e *Env) loginState(account string) (loggedIn, known bool) { return e.logins().State(account) }
