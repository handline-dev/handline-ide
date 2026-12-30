// Package adminwrites serves the founder's configuration writes:
// schedules, settings, an account's cap and alias. They write files, so an effect and its write_effects
// record cannot be one transaction: each writes what a retry writes again and records its result once the write is done.
package adminwrites

import (
	"database/sql"
	"os"
	"strings"

	"github.com/handline/handline/go/accounts/ghlogin"
	"github.com/handline/handline/go/accounts/weblogin"
	"github.com/handline/handline/go/data/actions"
	"github.com/handline/handline/go/data/github"
	"github.com/handline/handline/go/internal/actioncancel"
	"github.com/handline/handline/go/internal/projectdir"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/yamlcompat"
	"github.com/handline/handline/go/protocol/rpc"
)

// Env is what the writes run on.
type Env struct {
	DB   *sql.DB
	Home string
	// Logins runs the web logins; nil serves neither account.login nor its cancel (action.cancel).
	Logins *weblogin.Manager
	// GitHub runs the people's GitHub logins; nil serves no github methods.
	GitHub *ghlogin.Manager
	// GitHubOn is each person connected to GitHub on a runner, as its heartbeat names them; nil lists this machine's only.
	GitHubOn func(node string) map[string]github.Who
	// Run runs the vendor's logout for account.remove and a removed person's accounts, and answers its exit code (-1 when it could not
	// run); nil runs the command.
	Run func(argv []string, env map[string]string) int
	// LogOutElsewhere logs an account out of every other machine it is logged in on, or says where it could not; nil logs out nowhere else.
	LogOutElsewhere func(account string) error
	// LogOutOn logs an account out of the runner node alone (nodes.Logins.LogOutOn); nil logs out of this machine only.
	LogOutOn func(node, account string) error
	// CanLogOutOn is why LogOutOn would ask node for no logout (nodes.Logins.CanLogOutOn), asked before sessions are ended for one.
	CanLogOutOn func(node, account string) error
	// StopForLogout ends the sessions of account's agents on the machine node, "" for this one, and keeps new ones off it until release
	// (compose.Parts.StopForLogout); nil ends none.
	StopForLogout func(node, account string) (release func(), err error)
	// LocalLoggedOut observes a successful logout on this machine.
	LocalLoggedOut func(account string)
	// NodeLoggedIn is, by account, the runners it is logged in on (nodes.Registry.LoggedIn); nil is none.
	NodeLoggedIn func() map[string][]string
	// LoginsElsewhere is, by node id, the folders an account may be logged in to on the other machines; nil knows none.
	LoginsElsewhere func(account string) (map[string][]string, error)
	// LogOutLeft begins logging out the logins removed accounts left on the other machines (team.LogoutsLeft); nil begins nothing.
	LogOutLeft func()
	// Changed tells the accounts topic that an account was added; nil tells no one.
	Changed func(account string)
	// ChannelSet has the master's Mac app follow the team's update channel once it was set; nil has none to.
	ChannelSet func()
	// NodesChanged tells the nodes topic that a setting node.status shows was written (cluster_name); nil tells no one.
	NodesChanged func()
	// Network is the network listener network_addresses moves; nil takes any hosts and moves nothing.
	Network Network
	// Machine is another machine of the cluster as its projects are made there, or why it cannot be reached; nil reaches none.
	Machine func(node string) (projectdir.Remote, error)
	// Cancels is where a login and a GitHub connection register their cancel for action.cancel; nil registers none.
	Cancels *actioncancel.Registry
}

// Network is the network listener as a network_addresses change moves it.
type Network interface {
	// Known refuses a host this machine cannot be reached on, naming the ones it can.
	Known(hosts []string) error
	// Relisten opens and closes the doors for the setting just written, and names the paired devices whose host is no longer served.
	Relisten() []string
}

// Register adds the writes to the server's table.
func Register(s *rpc.Server, e *Env) {
	s.Register("folder.clone", rpc.Method{Waits: true, Handler: e.folderClone})
	s.Register("repo.set", rpc.Method{Handler: e.repoSet})
	s.Register("schedule.adopt", rpc.Method{Handler: e.scheduleAdopt})
	s.Register("account.read_usage", rpc.Method{Handler: e.accountReadUsage})
	s.Register("account.add", rpc.Method{Handler: e.accountAdd})
	s.Register("accounts.discover", rpc.Method{Read: true, Handler: e.accountsDiscover})
	s.Register("account.adopt", rpc.Method{Handler: e.accountAdopt})
	s.Register("setup.scan", rpc.Method{Read: true, Handler: e.setupScan})
	s.Register("setup.bring", rpc.Method{Handler: e.setupBring})
	// Unkept and OwnEvent: a dry run writes and records nothing, and a removal that happened is judged again by a retry (no such account).
	s.Register("account.remove", rpc.Method{Unkept: true, OwnEvent: true, Handler: e.accountRemove})
	s.Register("account.logout", rpc.Method{Handler: e.accountLogout})
	if e.GitHub != nil {
		e.registerGitHub(s)
	}
	if e.Logins != nil {
		s.Register("account.login", rpc.Method{Handler: e.accountLogin, Fresh: e.freshLogin})
		e.cancelsAs(actions.KindLogin, e.accountLoginCancel)
		s.Register("account.login_code", rpc.Method{Unkept: true, Handler: e.accountLoginCode})
	}
}

// cancelsAs has action.cancel cancel an action of kind through its own cancel method, handed the login the action began.
func (e *Env) cancelsAs(kind string, cancel func(*rpc.Conn, map[string]any) (any, error)) {
	if e.Cancels == nil {
		return
	}
	e.Cancels.Add(kind, func(c *rpc.Conn, row actions.Row) (any, error) {
		id, _ := row.Facts["login_id"].(string)
		if id == "" {
			return nil, refused("The login has not started yet.", "state")
		}
		return cancel(c, map[string]any{"login_id": id})
	})
}

func notFound(what, name, message string) *rpc.Error {
	e := rpc.NotFoundError(message)
	e.Data = map[string]any{"what": what, "name": name}
	return e
}

func refused(msg, gate string) *rpc.Error { return rpc.Refused(msg, gate, "") }

// text is a string that is not blank; when it is optional and absent, ok is false.
func text(p map[string]any, key string, required bool) (s string, ok bool, err error) {
	v := p[key]
	if v == nil && !required {
		return "", false, nil
	}
	s, isStr := v.(string)
	if !isStr || strings.TrimSpace(s) == "" {
		return "", false, rpc.BadParam(key+" is text and not empty", key)
	}
	return s, true, nil
}

func (e *Env) agentNamed(p map[string]any, key string) (string, error) {
	name, ok := p[key].(string)
	if !ok || name == "" {
		return "", rpc.BadParam(key+" is an agent's name", key)
	}
	for _, a := range paths.ListAgents(e.Home) {
		if a == name {
			return name, nil
		}
	}
	return "", notFound("agent", name, "no such agent: "+name)
}

func (e *Env) accountNamed(p map[string]any) (string, error) {
	name, ok := p["account"].(string)
	if !ok || name == "" {
		return "", rpc.BadParam("account is a name", "account")
	}
	for _, a := range paths.ListAccounts(e.Home) {
		if a == name {
			return name, nil
		}
	}
	return "", notFound("account", name, "no such account: "+name)
}

// wrote records the result of a write that is done, and answers it.
func wrote(c *rpc.Conn, said string, more map[string]any) (any, error) {
	return c.Effect(func(*sql.Tx) (map[string]any, error) {
		out := map[string]any{"accepted": true, "said": said}
		for k, v := range more {
			out[k] = v
		}
		return out, nil
	})
}

// configFile is config.yaml as a write keeps it: every other setting stays. A missing or empty file is empty; one that is not a mapping is not
// overwritten.
type configFile struct {
	path  string
	pairs []yamlcompat.Pair
}

func (e *Env) readConfig() (*configFile, error) {
	path := paths.ConfigFile(e.Home)
	b, err := os.ReadFile(path)
	if os.IsNotExist(err) || (err == nil && strings.TrimSpace(string(b)) == "") {
		return &configFile{path: path}, nil
	}
	if err != nil {
		return nil, err
	}
	pairs, isMap, err := yamlcompat.ParsePairs(string(b))
	if err != nil {
		return nil, err
	}
	if !isMap {
		return nil, &yamlcompat.ConfigError{Msg: path + " is not a mapping; not overwriting it"}
	}
	return &configFile{path, pairs}, nil
}

func (c *configFile) set(k string, v any) {
	if v == nil {
		for i, p := range c.pairs {
			if p.Key == k {
				c.pairs = append(c.pairs[:i:i], c.pairs[i+1:]...)
				return
			}
		}
		return
	}
	for i, p := range c.pairs {
		if p.Key == k {
			c.pairs[i].Val = v
			return
		}
	}
	c.pairs = append(c.pairs, yamlcompat.Pair{Key: k, Val: v})
}

// save replaces config.yaml in one step, so a reader sees the old file or the new.
func (c *configFile) save() error {
	out, err := yamlcompat.Dump(c.pairs)
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dirOf(c.path), ".config.yaml.*.tmp")
	if err != nil {
		return err
	}
	_, werr := tmp.WriteString(out)
	if werr == nil {
		werr = tmp.Chmod(0o644)
	}
	if cerr := tmp.Close(); werr == nil {
		werr = cerr
	}
	if werr != nil {
		os.Remove(tmp.Name())
		return werr
	}
	if err := os.Rename(tmp.Name(), c.path); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

func dirOf(path string) string {
	if i := strings.LastIndexByte(path, '/'); i >= 0 {
		return path[:i]
	}
	return "."
}
