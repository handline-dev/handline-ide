package settingsreg

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/handline/handline/go/accounts/usage"
	"github.com/handline/handline/go/agentctl/agent"
	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/actor"
	"github.com/handline/handline/go/kit/joined"
	"github.com/handline/handline/go/kit/paths"
)

// Source reads values: the database and the home.
type Source struct {
	DB   *sql.DB
	Home string
	// Apps is the Mac app on a device by its node id, as the app reported itself; false when none is open there. nil: none known.
	Apps func(node string) (MacApp, bool)
}

// MacApp is a device's Mac app as it reports itself: the update channel it uses and its build's own; both "" for a build that reads
// no updates (a checkout).
type MacApp struct{ Channel, Own string }

// Item is one setting at one scope: the value in force, what it stands at without a value of its own there, who changed it last, and
// for a cluster value, the agents (a rule: the workspaces) whose own value differs from it.
type Item struct {
	Def
	Scope, Target  string
	Value, Default any
	Differs        bool
	ChangedBy      string
	ChangedAt      int64
	Differ         []string
}

// at is what a read of one scope needs once.
type at struct {
	s        Source
	raw      usage.Config
	cluster  map[string]any
	roster   *team.Roster
	changes  map[[3]string]change
	cfgs     map[string]team.Config
	forms    map[string]team.Settings
	accounts map[string]map[string]any // the accounts' rows, read once per read
	kept     bool                      // an agent's mode and effort as its row keeps them, not as a session starts with them
}

type change struct {
	by string
	at int64
}

func (s Source) open() (*at, error) {
	ch, err := changes(s.DB)
	if err != nil {
		return nil, err
	}
	roster := team.NewRoster(s.Home)
	roster.Models = sync.OnceValue(func() map[string][]agent.Model { return team.ToolModels(s.Home) })
	return &at{s: s, raw: usage.LoadConfig(s.Home), cluster: ClusterValues(s.Home, s.DB), roster: roster, changes: ch,
		cfgs: map[string]team.Config{}, forms: map[string]team.Settings{}}, nil
}

// Target is scope's target named as the reads and writes keep it: an agent's key, a workspace's id as text, a device's node id (the
// daemon's own when none is named; a device is named by its name, its id or its node id), an account's name; "" for the cluster. err is
// a *NotFound for one that is not there.
func (s Source) Target(scope, name string) (string, error) {
	switch scope {
	case Cluster:
		return "", nil
	case Agent:
		k, err := paths.AgentKeyIn(s.DB, name)
		if err != nil {
			return "", err
		}
		if k == "" {
			return "", &NotFound{What: "agent", Name: name}
		}
		return k, nil
	case Workspace:
		id, ok, err := team.WorkspaceID(s.DB, name)
		if err != nil {
			return "", err
		}
		if !ok {
			return "", &NotFound{What: "workspace", Name: name}
		}
		return strconv.FormatInt(id, 10), nil
	case Device:
		self := joined.NodeIDOf(s.Home)
		if name == "" || name == self {
			return self, nil
		}
		return s.deviceNode(name)
	case Account:
		if !slices.Contains(paths.ListAccounts(s.Home), name) {
			return "", &NotFound{What: "account", Name: name}
		}
		return name, nil
	case Person:
		if _, ok, err := team.PersonAccountSplit(s.DB, name); err != nil || !ok {
			return "", cmp.Or(err, error(&NotFound{What: "person", Name: name}))
		}
		return name, nil
	}
	return "", fmt.Errorf("%s is not a scope (cluster, workspace, agent, device, account or person)", scope)
}

// deviceNode is the node id of the machine name names: its device's name as a person sees it (letters regardless of case), its device's
// id, or the node id itself. A name no machine has, or one two machines share (pairing does not keep names apart), is a *NotFound
// listing what would do: the names, or for a shared one the ids of the devices that have it.
func (s Source) deviceNode(name string) (string, error) {
	rows, err := s.DB.QueryContext(context.Background(), "SELECT n.id, COALESCE(d.id, ''), COALESCE(d.name, '') FROM nodes n LEFT JOIN devices d ON d.id = n.device ORDER BY d.name COLLATE NOCASE")
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var named, ids, known []string
	for rows.Next() {
		var node, device, label string
		if err := rows.Scan(&node, &device, &label); err != nil {
			return "", err
		}
		if name == node || (device != "" && name == device) {
			return node, nil
		}
		if label != "" {
			known = append(known, label)
			if strings.EqualFold(label, name) {
				named, ids = append(named, node), append(ids, device)
			}
		}
	}
	if err := rows.Err(); err != nil {
		return "", err
	}
	switch len(named) {
	case 0:
		return "", &NotFound{What: "device", Name: name, Known: slices.Compact(known)}
	case 1:
		return named[0], nil
	}
	return "", &NotFound{What: "device", Name: name, Known: ids, Shared: true}
}

// NotFound is a target that is not there, or a name Shared by several; Known, when set, are the names that would do.
type NotFound struct {
	What, Name string
	Known      []string
	Shared     bool
}

func (e *NotFound) Error() string {
	if e.Shared {
		return fmt.Sprintf("%d %ss are called %s: name one by its id (one of: %s)", len(e.Known), e.What, e.Name, strings.Join(e.Known, ", "))
	}
	if len(e.Known) > 0 {
		return fmt.Sprintf("no such %s: %s (one of: %s)", e.What, e.Name, strings.Join(e.Known, ", "))
	}
	return fmt.Sprintf("no such %s: %s", e.What, e.Name)
}

// Items is every setting kept at scope for target (from Target), in Defs order.
func (s Source) Items(scope, target string) ([]Item, error) {
	a, err := s.open()
	if err != nil {
		return nil, err
	}
	var out []Item
	for _, d := range Defs {
		if !d.Has(scope) {
			continue
		}
		it, err := a.item(d, scope, target)
		if err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	if slices.Contains(envScopes, scope) {
		env, err := a.envDefs(scope, target)
		if err != nil {
			return nil, err
		}
		for _, d := range env {
			it, err := a.item(d, scope, target)
			if err != nil {
				return nil, err
			}
			out = append(out, it)
		}
	}
	if scope == Cluster {
		if err := a.differs(out); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// Current is one setting at scope for target as it is kept, without Differ: what a write judges its change by. An agent's mode and effort
// are its row's here, where Items and Item have them as a session starts with them.
func (s Source) Current(d Def, scope, target string) (Item, error) {
	a, err := s.open()
	if err != nil {
		return Item{}, err
	}
	a.kept = true
	return a.item(d, scope, target)
}

// Item is one setting at scope for target, with Differ for the cluster.
func (s Source) Item(d Def, scope, target string) (Item, error) {
	a, err := s.open()
	if err != nil {
		return Item{}, err
	}
	it, err := a.item(d, scope, target)
	if err != nil || scope != Cluster {
		return it, err
	}
	one := []Item{it}
	err = a.differs(one)
	return one[0], err
}

func (a *at) item(d Def, scope, target string) (Item, error) {
	it := Item{Def: d, Scope: scope, Target: target}
	var err error
	switch {
	case d.store == storeEnv:
		err = a.envValue(&it)
	case d.store == storeAcct:
		err = a.accountValue(&it)
	case d.store == storePerson:
		err = a.personValue(&it)
	case scope == Cluster:
		err = a.clusterValue(&it)
	case scope == Agent:
		err = a.agentValue(&it)
	case d.StoreAt(scope) == storeWS:
		err = a.workspaceValue(&it)
	case d.store == storeNode:
		err = a.nodeValue(&it)
	case scope == Workspace:
		err = a.ruleValue(&it)
	case scope == Device:
		a.appValue(&it)
	}
	if err != nil {
		return it, err
	}
	kept, err := changeTarget(a.s.DB, scope, target, d.Key)
	if c, ok := a.changes[[3]string{scope, kept, d.Key}]; ok {
		it.ChangedBy, it.ChangedAt = c.by, c.at
	}
	return it, err
}

func (a *at) clusterValue(it *Item) error {
	d := it.Def
	it.Default = d.Default
	switch d.store {
	case storeRule:
		r, own, err := a.rule(team.MachineRules, d.Key)
		if err != nil {
			return err
		}
		it.Value, it.Differs = r.Value, own
		if own && it.ChangedBy == "" {
			it.ChangedBy, it.ChangedAt = r.SetBy, r.SetAt
		}
		return nil
	case storeMeta:
		it.Value = a.cluster[d.Key]
		return nil
	}
	it.Value = a.cluster[d.ClusterKey()]
	raw, set := a.raw[d.ClusterKey()]
	it.Differs = set && (d.Default == nil || !Same(raw, d.Default))
	return nil
}

// agentValue is the agent's own value over the cluster's: a config key its row overrides, or a field of its own.
func (a *at) agentValue(it *Item) error {
	d := it.Def
	cfg, err := a.config(it.Target)
	if err != nil {
		return err
	}
	if d.store == storeConfig {
		it.Default = a.cluster[d.Key]
		it.Value = it.Default
		if own, ok := d.conf.Own(cfg); ok {
			it.Value, it.Differs = own, !Same(own, it.Default)
		}
		return nil
	}
	form, err := a.form(it.Target)
	if err != nil {
		return err
	}
	it.Value = FieldValue(d, form[d.Key])
	it.Default = d.Default
	switch d.Key {
	case "model", "effort":
		vendor, _, _ := team.Parts(cfg)
		it.Default = a.cluster[config.NewModel[vendor].Name]
		if d.Key == "effort" {
			it.Default = a.cluster[config.NewEffort[vendor].Name]
		}
	case "sandbox":
		it.Default = a.roster.SandboxOn("", team.Config{})
	case "look": // no default: one the daemon gave, or none yet; a reset clears it and the daemon gives one again
		if form[d.Key] == "" {
			it.Value = nil
		}
		it.Differs = it.Value != nil
		return nil
	}
	it.Differs = it.Default != nil && !Same(it.Value, it.Default)
	if a.kept {
		return nil
	}
	return a.inForce(it, cfg, form)
}

// inForce makes an agent's mode or effort the one a session starts with, its default too; Differs stays about what its row keeps, so a
// value the workspace's mode_max or the model hides can still be reset.
func (a *at) inForce(it *Item, cfg team.Config, form team.Settings) error {
	switch it.Key {
	case "mode":
		held, err := a.roster.HeldOf(it.Target)
		if err != nil {
			return err
		}
		it.Value, it.Default = form["mode_in_force"], held.CapMode(team.DefaultMode)
	case "effort":
		it.Value = form["effort_in_force"]
		if def, ok := it.Default.(string); ok {
			vendor, _, _ := team.Parts(cfg)
			it.Default = a.roster.LaunchEffort(vendor, team.Config{"model": cfg["model"], "effort": def})
		}
	}
	return nil
}

// config is the agent's row, read once per read.
func (a *at) config(agent string) (team.Config, error) {
	if c, ok := a.cfgs[agent]; ok {
		return c, nil
	}
	c, err := a.roster.Read(agent)
	if err == nil {
		a.cfgs[agent] = c
	}
	return c, err
}

// form is the agent's fields as text, read once per read.
func (a *at) form(agent string) (team.Settings, error) {
	if f, ok := a.forms[agent]; ok {
		return f, nil
	}
	f, err := a.roster.SettingsOf(a.s.DB, agent, "")
	if err == nil {
		a.forms[agent] = f
	}
	return f, err
}

// FieldValue is an agent field's text (team.Settings) as d's kind.
func FieldValue(d Def, text string) any {
	switch d.Kind {
	case Bool:
		return text == "on"
	case Int:
		n, _ := strconv.ParseInt(text, 10, 64)
		return n
	}
	return text
}

func (a *at) rule(ws int64, key string) (team.KeptRule, bool, error) {
	rules, err := team.KeptRules(a.s.DB, ws)
	if err != nil {
		return team.KeptRule{}, false, err
	}
	for _, r := range rules {
		if r.Key == key {
			return r, ws == team.MachineRules || r.Source == "workspace", nil
		}
	}
	return team.KeptRule{Key: key}, false, nil
}

func (a *at) ruleValue(it *Item) error {
	ws, err := strconv.ParseInt(it.Target, 10, 64)
	if err != nil {
		return err
	}
	machine, _, err := a.rule(team.MachineRules, it.Key)
	if err != nil {
		return err
	}
	r, own, err := a.rule(ws, it.Key)
	if err != nil {
		return err
	}
	it.Default, it.Value, it.Differs = machine.Value, r.Value, own
	if own {
		it.ChangedBy, it.ChangedAt = r.SetBy, r.SetAt
	}
	return nil
}

// workspaceValue is the workspace's own icon, tint or session mode, from its row.
func (a *at) workspaceValue(it *Item) error {
	var icon, mode string
	var tint sql.NullInt64
	if err := a.s.DB.QueryRowContext(context.Background(), "SELECT icon, tint, session_mode FROM workspaces WHERE id = ?", it.Target).Scan(&icon, &tint, &mode); err != nil {
		return err
	}
	switch it.Key {
	case "icon":
		it.Value, it.Default = icon, ""
	case "tint":
		it.Default = nil
		if tint.Valid {
			it.Value = tint.Int64
		}
	case "session_mode":
		if !slices.Contains(team.SessionModes, mode) {
			mode = "chat"
		}
		it.Value, it.Default = mode, "chat"
	}
	it.Differs = !Same(it.Value, it.Default)
	return nil
}

// nodeValue is the machine's switch, CPU limit, share or the people it shares with, from its node row; a machine with no row is On with no
// limit, and shares as the owner's.
func (a *at) nodeValue(it *Item) error {
	var on bool
	var pct, person sql.NullInt64
	var share, with sql.NullString
	err := a.s.DB.QueryRowContext(context.Background(), "SELECT working, cpu_limit_pct, share, share_with, person FROM nodes WHERE id = ?", it.Target).Scan(&on, &pct, &share, &with, &person)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if errors.Is(err, sql.ErrNoRows) {
		on = true
	}
	it.Default = it.Def.Default
	switch it.Key {
	case "on":
		it.Value = on
	case "cpu_limit_pct":
		if pct.Valid && pct.Int64 > 0 {
			it.Value = pct.Int64
		}
	case ShareKey:
		var err error
		if it.Default, err = shareDefault(a.s.DB, person); err != nil {
			return err
		}
		it.Value = it.Default
		if share.Valid {
			it.Value = share.String
		}
	case ShareWithKey:
		it.Default, it.Value = []string{}, sharePeople(with)
	}
	it.Differs = !Same(it.Value, it.Default)
	return nil
}

// shareDefault is share's value on a machine of person (NULL for the master's own row before it has one) that set none: ShareTeam on the
// owner's, ShareOff on another person's.
func shareDefault(q *sql.DB, person sql.NullInt64) (string, error) {
	owner, err := actor.Owner(q)
	if err != nil && !errors.Is(err, actor.ErrNoOwner) {
		return "", err
	}
	if !person.Valid || actor.Key(actor.Person, person.Int64) == owner {
		return ShareTeam, nil
	}
	return ShareOff, nil
}

// sharePeople is the person keys a share_with column holds, none when it is empty or not a list.
func sharePeople(with sql.NullString) []string {
	var keys []string
	if with.Valid {
		_ = json.Unmarshal([]byte(with.String), &keys)
	}
	if keys == nil {
		keys = []string{}
	}
	return keys
}

// validPersonKeys is whether every key names a person.
func validPersonKeys(keys []string) bool {
	return !slices.ContainsFunc(keys, func(k string) bool {
		kind, _, ok := actor.Parse(k)
		return !ok || kind != actor.Person
	})
}

// Share is what a machine shares in force.
type Share = nodes.Share

// ShareOf is node's share in force, as its Items say: its own, else its person's default (shareDefault).
func ShareOf(q *sql.DB, node string) (Share, error) {
	share, with, person, err := db.NodeShare(q, node)
	if err != nil {
		return Share{}, err
	}
	out := Share{Mode: share.String, With: sharePeople(with)}
	if person.Valid {
		out.Person = actor.Key(actor.Person, person.Int64)
	} else if out.Person, err = actor.Owner(q); err != nil && !errors.Is(err, actor.ErrNoOwner) {
		return Share{}, err
	}
	if !share.Valid {
		if out.Mode, err = shareDefault(q, person); err != nil {
			return Share{}, err
		}
	}
	return out, nil
}

// accountValue is the account's alias, recovery, pause, month cycle, its last day or plan fee, from its row.
func (a *at) accountValue(it *Item) error {
	if a.accounts == nil {
		rows, err := usage.ReadAccountRows(a.s.DB)
		if err != nil {
			return err
		}
		a.accounts = rows
	}
	row := a.accounts[it.Target]
	it.Default = it.Def.Default
	switch it.Key {
	case "label":
		label, _ := row["label"].(string)
		if label == it.Target {
			label = ""
		}
		it.Value = label
	case "recover":
		it.Value = row["usage_recover"] != false
	case "paused":
		it.Value = row["paused"] == true
	case "cycle":
		it.Value = row["month_cycle"] == true
	case "cycle_end":
		it.Value = row["sub_end"]
	case "plan_fee":
		it.Value = row["plan_fee"]
	}
	it.Differs = !Same(it.Value, it.Default)
	return nil
}

// personValue is the person's own account_split, from their row; none is manual.
func (a *at) personValue(it *Item) error {
	split, _, err := team.PersonAccountSplit(a.s.DB, it.Target)
	it.Default, it.Value = it.Def.Default, it.Def.Default
	if split != "" {
		it.Value = split
	}
	it.Differs = split != "" // a value of their own, even manual: it is their answer, so they are not asked again
	return err
}

// appValue is the channel the device's Mac app uses, beside its build's own; none when no app is open there or it reads no updates.
func (a *at) appValue(it *Item) {
	if a.s.Apps == nil {
		return
	}
	if app, ok := a.s.Apps(it.Target); ok && app.Channel != "" && app.Own != "" {
		it.Value, it.Default, it.Differs = app.Channel, app.Own, app.Channel != app.Own
	}
}

// differs fills each cluster item's Differ: the agents whose own value differs, a helper only for a value kept on its own row, or for a
// rule the workspaces with their own.
func (a *at) differs(items []Item) error {
	agents := paths.ListAgents(a.s.Home)
	for i := range items {
		d := items[i].Def
		switch {
		case d.store == storeRule:
			rows, err := a.s.DB.Query("SELECT w.name FROM workspace_settings s JOIN workspaces w ON w.id = s.workspace WHERE s.key = ? ORDER BY w.name", d.Key)
			if err != nil {
				return err
			}
			for rows.Next() {
				var n string
				if err := rows.Scan(&n); err != nil {
					rows.Close()
					return err
				}
				items[i].Differ = append(items[i].Differ, n)
			}
			rows.Close()
			if err := rows.Err(); err != nil {
				return err
			}
		case d.Has(Agent):
			for _, ag := range agents {
				at, err := changeTarget(a.s.DB, Agent, ag, d.Key)
				if err != nil {
					return err
				}
				if at != ag {
					continue
				}
				it, err := a.item(d, Agent, ag)
				var gone *team.NotRegistered
				if errors.As(err, &gone) {
					continue
				}
				if err != nil {
					return err
				}
				if it.Differs {
					items[i].Differ = append(items[i].Differ, ag)
				}
			}
		}
	}
	return nil
}

// Same is whether two values are the same setting value: numbers by value, lists as sets.
func Same(x, y any) bool {
	if n, ok := asInt(x); ok {
		m, ok := asInt(y)
		return ok && n == m
	}
	if l, ok := asList(x); ok {
		m, ok := asList(y)
		if !ok {
			return false
		}
		for _, s := range l {
			if !slices.Contains(m, s) {
				return false
			}
		}
		for _, s := range m {
			if !slices.Contains(l, s) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(x, y)
}

func asInt(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if n == float64(int64(n)) {
			return int64(n), true
		}
	case json.Number:
		i, err := n.Int64()
		return i, err == nil
	}
	return 0, false
}

func asList(v any) ([]string, bool) {
	switch l := v.(type) {
	case []string:
		return l, true
	case []any:
		out := make([]string, 0, len(l))
		for _, x := range l {
			s, ok := x.(string)
			if !ok {
				return nil, false
			}
			out = append(out, s)
		}
		return out, true
	}
	return nil, false
}

// changes is every recorded last change, by scope, target and key.
func changes(q db.Q) (map[[3]string]change, error) {
	rows, err := q.Query("SELECT scope, target, key, changed_by, changed_at FROM setting_changes")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[[3]string]change{}
	for rows.Next() {
		var k [3]string
		var c change
		if err := rows.Scan(&k[0], &k[1], &k[2], &c.by, &c.at); err != nil {
			return nil, err
		}
		out[k] = c
	}
	return out, rows.Err()
}

// changeTarget is the target key's last change is recorded at: where its value is kept.
func changeTarget(q db.Q, scope, target, key string) (string, error) {
	if team.EnvName(key) != "" {
		return team.EnvTarget(q, scope, target)
	}
	return team.SettingTarget(q, scope, target, key)
}

// Record keeps who changed key at scope and target, and when.
func Record(q db.Q, scope, target, key, by string, now int64) error {
	target, err := changeTarget(q, scope, target, key)
	if err != nil {
		return err
	}
	return db.RecordSettingChange(q, scope, target, key, by, now)
}
