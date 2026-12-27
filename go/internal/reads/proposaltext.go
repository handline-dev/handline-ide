package reads

import (
	"cmp"
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/kit/addr"
	"github.com/handline/handline/go/kit/words"
	"github.com/handline/handline/go/scheduler/cronspec"
	"github.com/handline/handline/go/taskboard/rulesfold"

	"github.com/handline/handline/go/kit/yamlcompat"
)

// flat is a proposal file: a map of scalars (the roster's dump writes nothing nested), keys in file order.
type flat struct {
	keys []string
	m    map[string]any
}

func (f flat) get(k string) any { return f.m[k] }

// text is a field as text: booleans as "True" and "False", "" for a missing one.
func (f flat) text(k string) string {
	switch v := f.m[k].(type) {
	case nil:
		return ""
	case string:
		return v
	case bool:
		if v {
			return "True"
		}
		return "False"
	default:
		return fmt.Sprint(v)
	}
}

// truthy is whether a field is set: not missing, "", false or 0.
func (f flat) truthy(k string) bool {
	switch v := f.m[k].(type) {
	case nil:
		return false
	case string:
		return v != ""
	case bool:
		return v
	case int64:
		return v != 0
	}
	return true
}

// parseFlat reads one proposal file: a map of null, booleans, integers and text, as the roster's dump writes it. A nested, flow
// or float value is an error, and the file is skipped.
func parseFlat(text string) (flat, error) {
	f := flat{m: map[string]any{}}
	pairs, ok, err := yamlcompat.ParsePairs(text)
	if err != nil {
		return f, err
	}
	if !ok {
		return f, fmt.Errorf("not a map")
	}
	for _, p := range yamlcompat.GroupOfOldAdds(pairs) {
		switch p.Val.(type) {
		case nil, bool, int64, string:
		case float64:
			return f, fmt.Errorf("%s: number that is not an integer", p.Key)
		default:
			return f, fmt.Errorf("%s: nested or flow value", p.Key)
		}
		f.keys = append(f.keys, p.Key)
		f.m[p.Key] = p.Val
	}
	return f, nil
}

var itemKey = regexp.MustCompile(`^i(\d+)\.(.+)$`)

// items are a team diff's steps: the `i<n>.<field>` keys grouped by n, in order of n.
func (f flat) items() []flat {
	groups := map[int]*flat{}
	var order []int
	for _, k := range f.keys {
		m := itemKey.FindStringSubmatch(k)
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		g, ok := groups[n]
		if !ok {
			g = &flat{m: map[string]any{}}
			groups[n] = g
			order = append(order, n)
		}
		g.keys = append(g.keys, m[2])
		g.m[m[2]] = f.m[k]
	}
	sort.Ints(order)
	out := make([]flat, len(order))
	for i, n := range order {
		out[i] = *groups[n]
	}
	return out
}

// settingsLines are a settings change as the card reads it: each pair old -> new, the sandbox entry it adds in words, and each reset with
// the default it falls back to.
func settingsLines(it flat, agent string) []string {
	keys, vals := it.sets()
	resets, defaults := it.resets()
	if len(keys)+len(resets) == 0 && !it.truthy("add.sandbox_allow") {
		return []string{"change the settings of " + addr.Ref(agent)}
	}
	out := make([]string, len(keys), len(keys)+len(resets))
	for i, k := range keys {
		if _, had := it.m["was."+k]; had { // the value it had when proposed
			out[i] = fmt.Sprintf("%s: %s -> %s", k, orStr(it.text("was."+k), "(none)"), orStr(vals[k], "(none)"))
			continue
		}
		out[i] = fmt.Sprintf("set %s of %s to %s", k, addr.Ref(agent), orStr(vals[k], "(none)"))
	}
	if it.truthy("add.sandbox_allow") {
		kind, value, _ := strings.Cut(it.text("add.sandbox_allow"), " ")
		out = append(out, team.SandboxEntry{Kind: kind, Value: value}.Phrase())
	}
	for _, k := range resets {
		out = append(out, fmt.Sprintf("%s: %s -> default %s", k, orStr(it.text("was."+k), "(none)"), orStr(defaults[k], "(none)")))
	}
	return out
}

// sets are the `set.<key>` fields, key to text, in file order.
func (f flat) sets() ([]string, map[string]string) { return f.prefixed("set.") }

// resets are a settings proposal's `reset.<key>` fields, key to the text of the default it goes back to, in file order.
func (f flat) resets() ([]string, map[string]string) { return f.prefixed("reset.") }

func (f flat) prefixed(prefix string) ([]string, map[string]string) {
	var keys []string
	vals := map[string]string{}
	for _, k := range f.keys {
		if key, ok := strings.CutPrefix(k, prefix); ok {
			keys = append(keys, key)
			vals[key] = f.text(k)
		}
	}
	return keys, vals
}

var stepOrder = []string{"team", "add", "rename", "settings", "schedule", "retire", "context"}

func stepIndex(kind string) int {
	for i, k := range stepOrder {
		if k == kind {
			return i
		}
	}
	return len(stepOrder)
}

func orStr(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}

func members(p flat) []string {
	var out []string
	for _, m := range strings.Split(p.text("members"), ",") {
		if m != "" {
			out = append(out, m)
		}
	}
	return out
}

// runCommand is a run proposal's command and cwd; the command is kept JSON-encoded, as a proposal file holds no line break.
func (f flat) runCommand() (command, cwd string) {
	_, vals := f.sets()
	if json.Unmarshal([]byte(vals["command"]), &command) != nil {
		command = vals["command"]
	}
	return command, vals["cwd"]
}

// runSecrets is the secrets a run proposal names, which its command gets in its environment.
func (f flat) runSecrets() []string {
	_, vals := f.sets()
	if vals["secrets"] == "" {
		return []string{}
	}
	return strings.Split(vals["secrets"], ",")
}

// secretAsk is what a secret proposal asks: the names to add, those whose value is a file, the scope, whether the adds are for runs
// only, and the kept names to delete and to move to runs only and to the sessions.
type secretAsk struct {
	adds, remove, toRuns, toEnv []string
	files                       map[string]bool
	scope                       string
	runs                        bool
}

func (f flat) secretAsk() secretAsk {
	_, vals := f.sets()
	list := func(k string) []string {
		var out []string
		for _, n := range strings.Split(vals[k], ",") {
			if n != "" {
				out = append(out, n)
			}
		}
		return out
	}
	files := map[string]bool{}
	for _, n := range list("files") {
		files[n] = true
	}
	return secretAsk{adds: list("names"), remove: list("remove"), toRuns: list("to_runs"), toEnv: list("to_env"), files: files,
		scope: vals["scope"], runs: vals["runs_only"] == "true"}
}

// title is the card's head: `retire a`, `bundle 3 changes`.
func (f flat) title() string {
	if f.text("kind") == rulesfold.ReviewKind {
		return "Consolidate your preferences"
	}
	if f.text("kind") == "bundle" {
		return fmt.Sprintf("bundle %d changes", len(f.items()))
	}
	if f.text("kind") == "team" { // the kind that makes a workspace
		return "workspace " + f.text("agent")
	}
	if f.text("kind") == "call" { // an agent's call of a write it may not make: the card says what it does
		return f.text("set.label")
	}
	return f.text("kind") + " " + addr.Ref(f.text("agent"))
}

// changeLines is what approving one change does, in words, a line for each thing it changes.
func changeLines(it flat) []string {
	kind, agent, to := it.text("kind"), it.text("agent"), it.text("to")
	switch kind {
	case rulesfold.ReviewKind:
		return rulesfold.ReviewLines(it.text("set.compaction"))
	case "add":
		line := "register " + addr.Ref(agent)
		for _, k := range []string{"group", "repo", "model", "effort", "vendor"} {
			if it.truthy(k) {
				line += ", " + k + " " + it.text(k)
			}
		}
		return []string{line}
	case "team":
		line := "create workspace " + agent
		if it.truthy("repo") {
			line += " (working in " + it.text("repo") + ")"
		}
		if m := members(it); len(m) > 0 {
			line += " with members " + strings.Join(m, ", ")
		}
		return []string{line}
	case "settings":
		return settingsLines(it, agent)
	case "context":
		keys, _ := it.sets()
		if len(keys) == 0 {
			return []string{"replace the standing context of " + addr.Ref(agent)}
		}
		out := make([]string, len(keys))
		for i, k := range keys {
			out[i] = fmt.Sprintf("replace %s of %s", k, addr.Ref(agent))
		}
		return out
	case "schedule":
		_, v := it.sets()
		switch v["action"] {
		case "remove":
			return []string{fmt.Sprintf("stop %s's schedule %s: %s", addr.Ref(agent), whenWords(v["cron_was"]), v["message_was"])}
		case "edit":
			return []string{fmt.Sprintf("change %s's schedule %s: %s\n  to %s: %s", addr.Ref(agent), whenWords(v["cron_was"]), v["message_was"],
				whenWords(v["cron"]), v["message"])}
		}
		return []string{fmt.Sprintf("schedule %s: %s for %s", whenWords(v["cron"]), v["message"], addr.Ref(agent))}
	case "rename":
		return []string{fmt.Sprintf("rename %s to %s", addr.Ref(agent), to)}
	case "retire":
		return []string{"retire " + addr.Ref(agent)}
	case "sandbox":
		_, v := it.sets()
		return []string{team.SandboxEntry{Kind: v["kind"], Value: v["value"]}.Phrase()}
	case "rules":
		keys, vals := it.sets()
		out := make([]string, len(keys))
		ref := func(k, v string) string { // land_by is kept as the agent's key
			if k == team.RuleLandBy || k == team.RuleScreenCheckBy {
				who, tail := strings.CutSuffix(v, team.FromMachine)
				names := team.Landers(who)
				for i, n := range names {
					names[i] = addr.Ref(n)
				}
				v = strings.Join(names, ", ")
				if tail {
					v += team.FromMachine
				}
			}
			return orStr(v, "(none)")
		}
		for i, k := range keys {
			then := vals[k] // of a set; a clear says what it leaves in force
			if then == "" {
				then = it.text("then." + k)
			}
			out[i] = fmt.Sprintf("%s: %s -> %s", k, ref(k, it.text("was."+k)), ref(k, then))
		}
		return out
	case "secret":
		ask := it.secretAsk()
		_, vals := it.sets()
		whose := addr.Ref(agent)
		if ask.scope == "agent" && vals["target"] != "" {
			whose = addr.Ref(vals["target"]) // a temp's are kept for the agent it was hired from
		}
		if ask.scope == "workspace" {
			whose += "'s workspace"
		}
		var out []string
		if len(ask.adds) > 0 {
			runs := ""
			if ask.runs {
				runs = ", for runs only"
			}
			out = append(out, fmt.Sprintf("keep the secrets %s for %s%s", strings.Join(ask.adds, ", "), whose, runs))
		}
		if len(ask.toRuns) > 0 {
			out = append(out, fmt.Sprintf("move %s of %s to runs only", strings.Join(ask.toRuns, ", "), whose))
		}
		if len(ask.toEnv) > 0 {
			out = append(out, fmt.Sprintf("move %s of %s to its sessions", strings.Join(ask.toEnv, ", "), whose))
		}
		if len(ask.remove) > 0 {
			out = append(out, fmt.Sprintf("delete %s of %s", strings.Join(ask.remove, ", "), whose))
		}
		return out
	case "hang":
		_, v := it.sets()
		what := cmp.Or(v["name"], v["ref"]) // a file's ref is an id no one reads
		out := []string{v["kind"] + ": " + what}
		if v["title"] != "" && v["title"] != what {
			out = append(out, "title: "+v["title"])
		}
		if v["piece"] != "" {
			out = append(out, "on: "+v["piece"])
		}
		return out
	case "run":
		command, cwd := it.runCommand()
		given := ""
		if names := it.runSecrets(); len(names) > 0 {
			given = ", given the secrets " + strings.Join(names, ", ")
		}
		return []string{fmt.Sprintf("run in %s%s, with its output told to %s: %s", cwd, given, addr.Ref(agent), command)}
	}
	return []string{cmp.Or(it.text("set.label"), kind+" "+addr.Ref(agent))} // a call's card says what the call does
}

// diff is what approving does, in words, one change per line (the spec's Proposal.diff; not a unified diff): the changes of a bundle in the
// order they are applied.
func (f flat) diff() string {
	var lines []string
	bundled := f.text("kind") == "bundle"
	for _, it := range f.steps() {
		for _, l := range changeLines(it) {
			if bundled && it.text("kind") == "settings" && !strings.HasPrefix(l, "set ") && !strings.HasPrefix(l, "change ") {
				l = addr.Ref(it.text("agent")) + " " + l // a bundle's steps may be several agents': each line says whose
			}
			lines = append(lines, l)
		}
	}
	return strings.Join(lines, "\n")
}

// steps are the proposal's changes in the order they are applied: itself, or a bundle's items.
func (f flat) steps() []flat {
	if f.text("kind") != "bundle" {
		return []flat{f}
	}
	items := f.items()
	sort.SliceStable(items, func(i, j int) bool { return stepIndex(items[i].text("kind")) < stepIndex(items[j].text("kind")) })
	return items
}

// subject is a digest of the fields that change what applying the proposal does: what proposal.decide checks back.
func (f flat) subject() string {
	fields := map[string]any{}
	for _, k := range []string{"kind", "agent", "to", "group", "repo", "model", "effort", "vendor",
		"response", "relation", "requested_by", "why", "members"} {
		fields[k] = f.get(k)
	}
	for _, k := range f.keys {
		shown := strings.HasPrefix(k, "was.") || f.text("kind") == "rules" && strings.HasPrefix(k, "then.")
		where := f.text("kind") == "settings" && (k == "scope" || k == "name")
		if shown || where || strings.HasPrefix(k, "repo.") || strings.HasPrefix(k, "set.") || strings.HasPrefix(k, "reset.") || k == "add.sandbox_allow" || k == "comment" || k == "template" || strings.HasPrefix(k, "saw.") || itemKey.MatchString(k) {
			fields[k] = f.get(k)
		}
	}
	return sha256Hex(sortedASCIIJSON(fields))
}

// whenWords is a schedule's times as the Schedules list says them, never its cron: "every weekday at 09:30", with its
// next times when no short sentence says it.
func whenWords(cron string) string {
	said, ok := cronspec.Describe(cron)
	if !ok || said == "" {
		return customTimes(cron, time.Now())
	}
	return strings.ToLower(said[:1]) + said[1:]
}

// customTimes is the next three times of a cron no sentence says, in the machine's zone as the runner reads it.
func customTimes(cron string, now time.Time) string {
	var next []string
	at, ok := cronspec.NextCronAfter(cron, now.Unix())
	for ; ok && len(next) < 3; at, ok = cronspec.NextCronAfter(cron, at) {
		next = append(next, time.Unix(at, 0).Format("Mon 2 Jan 15:04"))
	}
	if len(next) == 0 {
		return "at custom times"
	}
	return "at custom times (next " + words.And(next) + ")"
}
