package reads

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/handline/handline/go/data/config"
	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/data/team"
	"github.com/handline/handline/go/internal/settingsreg"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/kit/textsafe"
)

// Asks is whether HowYouWork holds the first lines of the person's asks: WithAsks only with their consent (recent_asks).
type Asks bool

const (
	WithAsks    Asks = true
	WithoutAsks Asks = false
)

const (
	askShown    = 200 // characters of a first ask kept
	asksPerRepo = 20  // newest sessions per folder whose first ask is kept
	askLines    = 200 // lines of a session file read for its first ask
)

// HowYouWork is the "How the person already works" section a workspace lead's first task carries: the tools the person signed in to
// (tools, the vendor of each account, as the caller reads them), the subagents found in user's ~/.claude/agents and each folder's
// .claude/agents (name and description), the names of user's skills and commands, and for each folder in folders its sessions in the
// last 30 days with, only when asks, the first line of the person's first message in each of its newest sessions. Built from files
// alone, with no model; nothing from it leaves the machine but to the lead's own account.
func HowYouWork(user string, tools, folders []string, asks Asks, now time.Time) string {
	var b strings.Builder
	b.WriteString("# How the person already works\n\nRead from their own Claude Code and Codex folders. Use it to propose the smallest team their work needs; it is theirs, so quote none of it outside this task.\n")
	section := func(title string, lines []string) {
		if len(lines) == 0 {
			return
		}
		b.WriteString("\n## " + title + "\n")
		for _, l := range lines {
			b.WriteString("- " + l + "\n")
		}
	}
	section("Tools signed in", tools)
	agentDirs := []string{filepath.Join(user, ".claude", "agents")}
	for _, f := range folders {
		agentDirs = append(agentDirs, filepath.Join(f, ".claude", "agents"))
	}
	var subagents []string
	for _, d := range agentDirs {
		subagents = append(subagents, subagentLines(d)...)
	}
	section("Subagents they use", subagents)
	section("Skills", dirNames(filepath.Join(user, ".claude", "skills")))
	commands := fileNames(filepath.Join(user, ".claude", "commands"), ".md")
	commands = append(commands, fileNames(filepath.Join(user, ".codex", "prompts"), ".md")...)
	for i, c := range commands {
		commands[i] = "/" + c
	}
	section("Commands", commands)
	section("Folders: sessions in the last 30 days", folderLines(user, folders, asks, now))
	return b.String()
}

// dirNames are the folders of dir (a link to one counts), sorted.
func dirNames(dir string) []string {
	return entryNames(dir, func(n string, isDir bool) (string, bool) { return n, isDir })
}

// fileNames are the files of dir ending in ext, that ext cut, sorted.
func fileNames(dir, ext string) []string {
	return entryNames(dir, func(n string, isDir bool) (string, bool) {
		return strings.TrimSuffix(n, ext), !isDir && strings.HasSuffix(n, ext)
	})
}

// entryNames are the names keep gives of the entries of dir, no dot entry among them; sorted, each once.
func entryNames(dir string, keep func(name string, isDir bool) (string, bool)) []string {
	entries, _ := os.ReadDir(dir)
	var out []string
	for _, e := range entries {
		n := e.Name()
		if strings.HasPrefix(n, ".") {
			continue
		}
		isDir := e.IsDir()
		if e.Type()&os.ModeSymlink != 0 {
			fi, err := os.Stat(filepath.Join(dir, n))
			isDir = err == nil && fi.IsDir()
		}
		if name, ok := keep(n, isDir); ok {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// subagentLines is `name: description` for each subagent file in dir, from its front matter (the file's name when it names none).
func subagentLines(dir string) []string {
	var out []string
	for _, n := range fileNames(dir, ".md") {
		name, desc := frontMatter(filepath.Join(dir, n+".md"))
		if name == "" {
			name = n
		}
		if desc == "" {
			out = append(out, name)
			continue
		}
		out = append(out, name+": "+cutLine(desc, askShown))
	}
	return out
}

// frontMatter is the name and description a Markdown file's leading --- block sets.
func frontMatter(path string) (name, desc string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, 64<<10))
	sc.Buffer(make([]byte, 0, 64<<10), 64<<10)
	if !sc.Scan() || strings.TrimSpace(sc.Text()) != "---" {
		return "", ""
	}
	for sc.Scan() {
		l := sc.Text()
		if strings.TrimSpace(l) == "---" {
			break
		}
		k, v, ok := strings.Cut(l, ":")
		if !ok {
			continue
		}
		v = strings.Trim(strings.TrimSpace(v), `"'`)
		switch strings.TrimSpace(k) {
		case "name":
			name = v
		case "description":
			desc = v
		}
	}
	return name, desc
}

// cutLine is s's first non-empty line, its spaces made one, cut to n characters.
func cutLine(s string, n int) string {
	for _, l := range strings.Split(s, "\n") {
		if l = strings.Join(strings.Fields(textsafe.Oneline(l)), " "); l != "" {
			if r := []rune(l); len(r) > n {
				return string(r[:n]) + "…"
			}
			return l
		}
	}
	return ""
}

type askSession struct {
	at   time.Time
	file string
	tool string
}

// folderLines is, for each folder, its sessions in the window and, with asks, the first ask of each of its newest ones.
func folderLines(user string, folders []string, asks Asks, now time.Time) []string {
	byRoot := sessionsByRoot(user, now)
	var out []string
	for _, f := range folders {
		ss := byRoot[realpath(f)]
		out = append(out, fmt.Sprintf("%s: %d sessions", f, len(ss)))
		if !asks {
			continue
		}
		sort.Slice(ss, func(i, j int) bool { return ss[i].at.After(ss[j].at) })
		for _, s := range ss[:min(len(ss), asksPerRepo)] {
			if ask := firstAsk(s.file, s.tool); ask != "" {
				out = append(out, "  - "+ask)
			}
		}
	}
	return out
}

// firstAsk is the first line of the first message the person typed in a session file, "" for none: a Claude Code transcript's first
// user line that is text and no command or system wrapper, a Codex rollout's first user_message.
func firstAsk(path, tool string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	r := bufio.NewReader(io.LimitReader(f, sessionReadMax))
	for range askLines {
		line, err := r.ReadBytes('\n')
		if text := askOf(line, tool); text != "" {
			return cutLine(text, askShown)
		}
		if err != nil {
			return ""
		}
	}
	return ""
}

func askOf(line []byte, tool string) string {
	text := claudeAsk(line)
	if tool == "codex" {
		text = codexAsk(line)
	}
	if wrapper(text) {
		return ""
	}
	return strings.TrimSpace(text)
}

// codexAsk is the person's words of a Codex rollout line, "" for a line that is no user_message.
func codexAsk(line []byte) string {
	var l struct {
		Type    string `json:"type"`
		Payload struct {
			Type    string `json:"type"`
			Message string `json:"message"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &l) != nil || l.Type != "event_msg" || l.Payload.Type != "user_message" {
		return ""
	}
	return l.Payload.Message
}

// claudeAsk is the text of a Claude Code transcript's user line, its first text part that is no wrapper; "" for a meta line or another kind.
func claudeAsk(line []byte) string {
	var l struct {
		Type    string `json:"type"`
		IsMeta  bool   `json:"isMeta"`
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}
	if json.Unmarshal(line, &l) != nil || l.Type != "user" || l.IsMeta {
		return ""
	}
	var text string
	if json.Unmarshal(l.Message.Content, &text) == nil {
		return text
	}
	var parts []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	_ = json.Unmarshal(l.Message.Content, &parts)
	for _, p := range parts {
		if p.Type == "text" && !wrapper(p.Text) {
			return p.Text
		}
	}
	return ""
}

// wrapper is text a tool wrote around the person's words, not the words: a command's or a reminder's tags, Claude Code's caveat.
func wrapper(s string) bool {
	s = strings.TrimSpace(s)
	return s == "" || strings.HasPrefix(s, "<") || strings.HasPrefix(s, "Caveat:")
}

// LeadFirstTaskNotes is supervisor.Env.TaskNotes: on the first task delivered to a workspace's contact that never held one, the path of
// the HowYouWork section of its workspace's folders, written once at that delivery (so the folders added during setup are in it) into the
// lead's own agent folder, which its session may read and which no other machine is sent; no message, comment or event holds its text.
// The person's asks are in it only when recent_asks is on in a config that reads. "" for any other delivery. A section that cannot be
// made is logged and the task goes out without it.
func LeadFirstTaskNotes(home string, logf func(string, ...any)) func(q db.Q, agent string, tid int64) (string, error) {
	return func(q db.Q, agent string, tid int64) (string, error) {
		t, err := team.LoadTeam(home)
		if err != nil {
			logf("how the person already works: the team is not read for task %d: %v", tid, err)
			return "", nil
		}
		if ws := t.TeamOf(agent); ws == "" || t.ContactOf(ws) != agent {
			return "", nil
		}
		if held, err := db.HeldOtherTask(q, agent, tid); err != nil || held {
			return "", err
		}
		path := filepath.Join(paths.AgentDir(home, agent), fmt.Sprintf("how-you-work-%d.md", tid))
		if _, err := os.Stat(path); err != nil {
			if err := writeHowYouWork(q, home, agent, path); err != nil {
				logf("how the person already works: not written for task %d: %v", tid, err)
				return "", nil
			}
		}
		return "How the person already works (read it before you propose agents): " + path, nil
	}
}

// writeHowYouWork writes agent's workspace's HowYouWork to path whole or not at all: a file there is never a part of one.
func writeHowYouWork(q db.Q, home, agent, path string) error {
	ws, ok, err := team.AgentWorkspace(q, agent)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("the lead is in no workspace")
	}
	folders, err := team.Folders(q, ws)
	if err != nil {
		return err
	}
	cfg, read := config.Load(home)
	text := HowYouWork(paths.UserHome(), signedIn(home), folders, Asks(read && settingsreg.OnIn(cfg, "recent_asks")), time.Now())
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".how-you-work-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if _, err := tmp.WriteString(text); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}

// signedIn is a line per tool with an account in Handline, and how many.
func signedIn(home string) []string {
	n := map[string]int{}
	for _, a := range paths.ListAccounts(home) {
		if v := team.AccountVendor(home, a); v != "" {
			n[v]++
		}
	}
	var out []string
	for _, v := range slices.Sorted(maps.Keys(n)) {
		out = append(out, fmt.Sprintf("%s: %d account(s)", v, n[v]))
	}
	return out
}

// sessionsByRoot is the sessions in the window before now, by the real path of the git folder each ran in.
func sessionsByRoot(user string, now time.Time) map[string][]askSession {
	byRoot := map[string][]askSession{}
	roots := map[string]string{}
	home := realpath(user)
	add := func(tool string) func(cwd string, at time.Time, file string) {
		return func(cwd string, at time.Time, file string) {
			root, ok := roots[cwd]
			if !ok {
				root = gitRootOf(cwd, home)
				roots[cwd] = root
			}
			if root != "" {
				byRoot[root] = append(byRoot[root], askSession{at, file, tool})
			}
		}
	}
	since := now.Add(-sessionWindow)
	claudeSessions(filepath.Join(user, ".claude", "projects"), since, add("claude"))
	codexSessions(filepath.Join(user, ".codex", "sessions"), since, add("codex"))
	return byRoot
}

// reviewKind is what the person uses that says review: "subagent", "skill" or "command" (a name or a subagent's description holding
// "review"), "" for none.
func reviewKind(user string, folders []string) string {
	says := func(s string) bool { return strings.Contains(strings.ToLower(s), "review") }
	dirs := []string{filepath.Join(user, ".claude", "agents")}
	for _, f := range folders {
		dirs = append(dirs, filepath.Join(f, ".claude", "agents"))
	}
	for _, d := range dirs {
		if slices.ContainsFunc(subagentLines(d), says) {
			return "subagent"
		}
	}
	if slices.ContainsFunc(dirNames(filepath.Join(user, ".claude", "skills")), says) {
		return "skill"
	}
	if slices.ContainsFunc(append(fileNames(filepath.Join(user, ".claude", "commands"), ".md"), fileNames(filepath.Join(user, ".codex", "prompts"), ".md")...), says) {
		return "command"
	}
	return ""
}
