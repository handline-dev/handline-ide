package main

import (
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/internal/hlclient"
)

// askVerb is one setting call in the app's words. The same call is a person's and an agent's: the daemon makes it, or for an agent
// turns it into a card for the owner, and says which.
type askVerb struct {
	noun, verb string
	method     string
	pos        []string          // the positional words, each a param of the method
	opts       map[string]string // an option and the param it sets
	need       []string          // options that must be given
	paths      []string          // params that are folders: made absolute from where hl is typed
	form       string            // the usage form after `hl <noun> <verb>`
	example    string
	conv       map[string]func(string) (any, bool)                                              // a param that is not a string
	prep       func(c *hlclient.Client, params map[string]any) (cleanup func(), problem string) // runs before the call
	// after follows what an accepted call began (its answer names an action) to its end: it prints what happens and answers how it ended.
	after func(c *hlclient.Client, params map[string]any, got map[string]any) (ok bool, said string)
	// follow reads how a call the daemon never answered ended, from the record the write made; found is false when there is none.
	follow func(c *hlclient.Client, params map[string]any, since time.Time) (ok bool, said string, found bool)
}

func integerParam(s string) (any, bool) {
	n, ok := integer(s)
	return n, ok
}

func onOff(s string) (any, bool) {
	switch s {
	case "on":
		return true, true
	case "off":
		return false, true
	}
	return nil, false
}

var askVerbs = []askVerb{
	{noun: "workspace", verb: "add-folder", method: "workspace.set", pos: []string{"workspace", "add_folder"}, paths: []string{"add_folder"},
		form: "<workspace> <path>", example: "hl workspace add-folder shop ~/code/shop-api"},
	{noun: "workspace", verb: "remove-folder", method: "workspace.set", pos: []string{"workspace", "remove_folder"}, paths: []string{"remove_folder"},
		form: "<workspace> <path>", example: "hl workspace remove-folder shop ~/code/shop-api"},
	{noun: "workspace", verb: "move", method: "workspace.move", pos: []string{"workspace", "machine"},
		form: "<workspace> <machine name or node id>", example: "hl workspace move shop 'Studio Mac'", prep: prepareMove, after: afterMove, follow: followMove},
	{noun: "workspace", verb: "move-now", method: "workspace.move.now", pos: []string{"workspace"},
		form: "<workspace>", example: "hl workspace move-now shop"},
	{noun: "device", verb: "rename", method: "device.rename", pos: []string{"device", "name"},
		form: `<device> "<name>"`, example: `hl device rename dev_1a2b3c "Studio Mac"`},
	{noun: "device", verb: "revoke", method: "device.revoke", pos: []string{"device"},
		form: "<device>", example: "hl device revoke dev_1a2b3c"},
	{noun: "device", verb: "make-master", method: "device.make_master", pos: []string{"device"},
		form: "<device> (it becomes the main computer)", example: "hl device make-master dev_1a2b3c"},
	{noun: "person", verb: "invite", method: "person.invite", opts: map[string]string{"--role": "role"},
		form: "[--role owner|member]", example: "hl person invite --role member"},
	{noun: "person", verb: "role", method: "person.set_role", pos: []string{"person", "role"},
		form: "<person p<n>> <owner|member>", example: "hl person role p3 member"},
	{noun: "person", verb: "remove", method: "person.remove", pos: []string{"person"},
		form: "<person p<n>>", example: "hl person remove p3"},
	{noun: "office", verb: "offer", method: "office.offer", pos: []string{"workspace", "layout"},
		form: "<workspace w<n>> <layout>", example: "hl office offer w3 loft"},
	{noun: "daemon", verb: "pause", method: "daemon.pause", opts: map[string]string{"--until": "until"},
		form: "[--until <RFC 3339 time>]", example: "hl daemon pause --until 2027-01-02T09:00:00Z"},
	{noun: "daemon", verb: "resume", method: "daemon.resume", form: "", example: "hl daemon resume"},
	{noun: "github", verb: "disconnect", method: "github.disconnect", pos: []string{"login"}, opts: map[string]string{"--machine": "machine"},
		need: []string{"--machine"}, form: "<login> --machine <node id> (hl github list names both)", example: "hl github disconnect octocat --machine node_1a2b"},
	{noun: "access", verb: "remove-rule", method: "access.rule_remove", pos: []string{"agent", "rule"},
		form: `<agent> "<rule>" (the rule as the agent's access list gives it)`, example: `hl access remove-rule ui "Bash(git push:*)"`},
	{noun: "screen", verb: "stop-allowing", method: "screen.always_remove", pos: []string{"bundle"},
		form: "<app bundle id>", example: "hl screen stop-allowing com.apple.finder"},
	{noun: "sandbox", verb: "stop-allowing", method: "sandbox.always_remove", pos: []string{"workspace", "kind", "value"},
		form: `<workspace w<n>> <host|command|write|cert> "<value>" ("" for cert)`, example: "hl sandbox stop-allowing w3 host pypi.org"},
	{noun: "agent", verb: "forget", method: "agent.memory.remove", pos: []string{"agent", "name"},
		form: "<agent> <note name or file>", example: "hl agent forget ui old-layout-note"},
	{noun: "lesson", verb: "remove", method: "lesson.remove", pos: []string{"id"}, conv: map[string]func(string) (any, bool){"id": integerParam},
		form: "<id>", example: "hl lesson remove 12"},
	{noun: "data", verb: "keep-copy", method: "data.keep_copy", pos: []string{"node", "on"}, conv: map[string]func(string) (any, bool){"on": onOff},
		form: "<node id> <on|off> (keep a copy of the board on that machine)", example: "hl data keep-copy node_1a2b on"},
	{noun: "account", verb: "remove", method: "account.remove", pos: []string{"account"},
		form: "<account>", example: "hl account remove work-2"},
	{noun: "folder", verb: "clone", method: "folder.clone", pos: []string{"url"}, opts: map[string]string{"--path": "path", "--machine": "machine"},
		paths: []string{"path"}, form: "<url> [--path <folder>] [--machine <node id>]", example: "hl folder clone https://github.com/acme/shop.git --path ~/code/shop"},
	{noun: "agent", verb: "move", method: "agent.move", pos: []string{"agent", "account"}, opts: map[string]string{"--model": "model"},
		form: "<agent> <account> [--model <id>]", example: "hl agent move ui work-2 --model gpt-5"},
	{noun: "tools", verb: "install", method: "tools.install", pos: []string{"tool"},
		form: "<claude|codex|git>", example: "hl tools install git"},
}

func (v askVerb) usage() string {
	return strings.TrimSpace(fmt.Sprintf("hl %s %s %s", v.noun, v.verb, v.form)) + ` [--why "<reason>"]`
}

// askVerbsOf is a noun's verbs, in the order they are listed.
func askVerbsOf(noun string) []askVerb {
	var out []askVerb
	for _, v := range askVerbs {
		if v.noun == noun {
			out = append(out, v)
		}
	}
	return out
}

// wrapAskVerbs puts the setting calls in front of each noun's own command, a noun with none of its own getting one.
func wrapAskVerbs() {
	nouns := map[string]bool{}
	for _, v := range askVerbs {
		nouns[v.noun] = true
	}
	for noun := range nouns {
		inner := commands[noun]
		commands[noun] = func(c *hlclient.Client, args []string) (int, bool) {
			if code, ok, matched := askCall(c, noun, args); matched {
				return code, ok
			}
			if inner == nil {
				return 0, false
			}
			return inner(c, args)
		}
	}
}

// hasOwnVerb is a verb the noun's own command takes, not one of the setting calls.
func hasOwnVerb(noun, word string) bool {
	return map[string]bool{
		"workspace:new": true, "workspace:rename": true, "workspace:delete": true, "device:pair": true, "device:join": true, "device:leave": true,
		"device:update": true, "device:app-account": true, "device:logout-local-accounts": true, "github:connect": true, "github:list": true,
		"office:show": true, "office:kinds": true, "office:history": true, "office:undo": true, "office:place": true, "office:move": true,
		"lesson:add": true, "lesson:merge": true, "lesson:list": true, "office:turn": true, "office:remove": true, "office:hang": true, "office:unhang": true,
	}[noun+":"+word]
}

// askCall runs the setting call args name; matched is false for a word that is none, and ok false for one given wrong arguments.
func askCall(c *hlclient.Client, noun string, args []string) (code int, ok, matched bool) {
	if len(args) == 0 {
		return 0, false, false
	}
	for _, v := range askVerbs {
		if v.noun != noun || v.verb != args[0] {
			continue
		}
		var valued []string
		for o := range v.opts {
			valued = append(valued, o)
		}
		valued = append(valued, "--why")
		sort.Strings(valued)
		p, parsedOK := parse(args[1:], valued, nil, nil)
		if !parsedOK {
			return bad()
		}
		if len(p.pos) != len(v.pos) {
			return bad()
		}
		params := map[string]any{}
		for i, name := range v.pos {
			val := p.pos[i]
			if slices.Contains(v.paths, name) {
				if val == "~" {
					val = "~/"
				}
				abs, err := filepath.Abs(expandHome(val))
				if err != nil {
					argProblem = fmt.Sprintf("the folder %q cannot be read: %v", val, err)
					return 0, false, true
				}
				val = abs
			}
			if conv := v.conv[name]; conv != nil {
				n, valid := conv(val)
				if !valid {
					argProblem = fmt.Sprintf("%s: %s is not a valid %s", v.usage(), val, name)
					return 0, false, true
				}
				params[name] = n
				continue
			}
			params[name] = val
		}
		for opt, name := range v.opts {
			if val, given := p.opt(opt); given {
				if slices.Contains(v.paths, name) {
					val = expandHome(val)
					if abs, err := filepath.Abs(val); err == nil {
						val = abs
					}
				}
				params[name] = val
			} else if slices.Contains(v.need, opt) {
				return bad()
			}
		}
		if why, given := p.opt("--why"); given {
			params["why"] = why
		}
		if v.prep != nil {
			cleanup, problem := v.prep(c, params)
			if problem != "" {
				argProblem = problem
				return 0, false, true
			}
			defer cleanup()
		}
		c.NoteVerbChain([]string{noun, v.verb})
		since := time.Now()
		done, text, got, unanswered := c.WrittenOrUnanswered(v.method, params)
		if action, began := got["action"].(map[string]any); done && began && v.after != nil {
			if _, kept := got["said"]; !kept { // a call that waited for the move has its end already
				done, text = v.after(c, params, action)
			}
		}
		if unanswered && v.follow != nil {
			if ok, said, found := v.follow(c, params, since); found {
				done, text, got = ok, said, nil
			}
		}
		return askSaid(done, text, got), true, true
	}
	return 0, false, false
}

func bad() (int, bool, bool) {
	if argProblem == "" {
		argProblem = "wrong words"
	}
	return 0, false, true
}

// askSaid prints what a setting call came to: "Done: <what changed>", or the owner's card the call became, or why it was refused.
func askSaid(ok bool, text string, got map[string]any) int {
	if !ok {
		fmt.Println(text)
		return 1
	}
	if got["accepted"] == false && got["proposal"] != nil {
		if text == "" {
			text = "Waiting for the owner"
		}
		fmt.Printf("%s (card %s)\n", text, line(got["proposal"]))
		return 0
	}
	if text == "" {
		fmt.Println("Done")
		return 0
	}
	fmt.Println("Done: " + text)
	return 0
}

// closeVerb is the setting call a wrong word was meant for, or nil: the same letters without dashes or case, or one a letter off.
func closeVerb(noun, word string) *askVerb {
	flat := func(s string) string { return strings.ReplaceAll(strings.ToLower(s), "-", "") }
	vs := askVerbsOf(noun)
	for i := range vs {
		if flat(vs[i].verb) == flat(word) {
			return &vs[i]
		}
	}
	for i := range vs {
		limit := 2
		if len(vs[i].verb) <= 5 {
			limit = 1
		}
		if editWithin(flat(vs[i].verb), flat(word), limit) {
			return &vs[i]
		}
	}
	return nil
}

// editWithin is whether a and b differ by at most n single-letter edits.
func editWithin(a, b string, n int) bool {
	prev := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur := make([]int, len(b)+1)
		cur[0] = i
		for j := 1; j <= len(b); j++ {
			cost := 1
			if a[i-1] == b[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(b)] <= n
}

// askHint is what refuseArgs adds under a refused `hl <noun> <word> ...`: the setting call meant, or the noun's setting calls.
func askHint(noun string, args []string) string {
	vs := askVerbsOf(noun)
	if len(vs) == 0 {
		return ""
	}
	if len(args) > 0 {
		for _, v := range vs {
			if v.verb == args[0] {
				return "" // the right verb, wrongly written: its usage line says so
			}
		}
		if len(args) > 0 && hasOwnVerb(noun, args[0]) {
			return ""
		}
		if noun == "agent" && len(args) < 2 {
			return "" // hl agent <name> reads one agent
		}
		if v := closeVerb(noun, args[0]); v != nil {
			return "did you mean: " + v.usage()
		}
	}
	var forms []string
	for _, v := range vs {
		forms = append(forms, v.usage())
	}
	return "settings you can ask for: " + strings.Join(forms, "   |   ")
}

func init() {
	wrapAskVerbs()
	for k, u := range deskUsages {
		usages[k] = u
	}
	for _, v := range askVerbs {
		usages[v.noun+" "+v.verb] = [2]string{v.usage(), v.example}
		if _, has := usages[v.noun]; !has {
			var forms []string
			for _, w := range askVerbsOf(v.noun) {
				forms = append(forms, w.usage())
			}
			usages[v.noun] = [2]string{strings.Join(forms, "   |   "), v.example}
		}
	}
}
