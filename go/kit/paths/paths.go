// Package paths is the layout of the handline home.
package paths

import (
	"crypto/sha256"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/kit/store"
)

// Getenv reads HANDLINE_<suffix>.
func Getenv(suffix string) (string, bool) {
	return os.LookupEnv("HANDLINE_" + suffix)
}

// UserHome is the user's home, or the test suite's stand-in for it. A test binary never gets the real one: with no TEST_ROOT set it gets
// a folder beside itself, in the build folder `go test` removes after the run, so a test that forgets to set one leaves nothing behind.
func UserHome() string {
	if t, ok := Getenv("TEST_ROOT"); ok && t != "" {
		return t
	}
	if testing.Testing() {
		return testRoot()
	}
	h, _ := os.UserHomeDir()
	return h
}

// Projects is the folder Handline makes project folders in when the person names none (a clone, a new workspace): ~/Handline,
// visible in Finder; "" when this user has no home folder.
func Projects() string {
	if h := UserHome(); h != "" {
		return filepath.Join(h, "Handline")
	}
	return ""
}

var testRoot = sync.OnceValue(func() string {
	exe, err := os.Executable()
	if err != nil {
		panic(fmt.Sprintf("a test binary needs a stand-in user home: %v", err))
	}
	d := filepath.Join(filepath.Dir(exe), "user-home")
	if err := os.MkdirAll(d, 0o700); err != nil {
		panic(fmt.Sprintf("a test binary needs a stand-in user home: %v", err))
	}
	return d
})

// Home is the handline home: the environment's, else ~/.handline.
func Home() string {
	if h, ok := Getenv("HOME"); ok && h != "" {
		return h
	}
	return filepath.Join(UserHome(), ".handline")
}

func DBFile(home string) string     { return filepath.Join(home, "db.sqlite") }
func SocketFile(home string) string { return filepath.Join(home, "daemon.sock") }

// ChatSocket is where the holder of agent's Chat session serves its frames: named by a hash, so the path stays short.
func ChatSocket(home, agent string) string {
	sum := sha256.Sum256([]byte(agent))
	return filepath.Join(home, "chat", fmt.Sprintf("%x.sock", sum[:6]))
}

// Commands is the command, main name first.
var Commands = []string{"hl", "handline"}

// Setenv sets HANDLINE_<suffix> in env.
func Setenv(env map[string]string, suffix, value string) {
	env["HANDLINE_"+suffix] = value
}

func ConfigFile(home string) string { return filepath.Join(home, "config.yaml") }
func MCPConfig(home string) string  { return filepath.Join(home, "shared", "mcp.json") }

// QuietDir is the folder a claude the daemon starts outside any worktree runs in: empty and its own, under the daemon's home, so a claude
// that walks its working folder finds nothing, and never inherits the daemon's (which may be / or the person's home).
func QuietDir() string {
	dir := filepath.Join(Home(), "run", "claude")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		dir = filepath.Join(os.TempDir(), "handline-claude")
		os.MkdirAll(dir, 0o755)
	}
	return dir
}

func AccountsDir(home string) string { return filepath.Join(home, "accounts") }
func StatusFile(home, acct string) string {
	return filepath.Join(AccountDir(home, acct), "status.json")
}
func AgentsDir(home string) string { return filepath.Join(home, "agents") }

// PeopleDir is the folder each person's own folders on this machine are under, people/<person key>: where a person's private store
// lives, so a shared machine keeps one person's apart from the next's.
func PeopleDir(home string) string { return filepath.Join(home, "people") }

// PersonDir is person's own folder on this machine.
func PersonDir(home, person string) string { return filepath.Join(PeopleDir(home), person) }

// RemoveCacheDir removes an agent's build caches. Go keeps its module cache read-only, so folders are made writable first.
func RemoveCacheDir(home, name string) error {
	d := CacheDir(home, name)
	_ = filepath.WalkDir(d, func(p string, e fs.DirEntry, err error) error {
		if err == nil && e.IsDir() {
			_ = os.Chmod(p, 0o755)
		}
		return nil
	})
	return os.RemoveAll(d)
}
func AgentStatusFile(home, name string) string {
	return filepath.Join(AgentDir(home, name), "status.json")
}
func HandoffNoteFile(home, agent string, ask int64) string {
	return filepath.Join(AgentDir(home, agent), "handoff-note-"+strconv.FormatInt(ask, 10)+".md")
}

// IsHandoffNote names only the per-ask files, never a stray terminal handoff or another agent file.
func IsHandoffNote(name string) bool {
	number, ok := strings.CutPrefix(name, "handoff-note-")
	if !ok {
		return false
	}
	number, ok = strings.CutSuffix(number, ".md")
	if !ok || number == "" {
		return false
	}
	for _, digit := range number {
		if digit < '0' || digit > '9' {
			return false
		}
	}
	return true
}

// HandoffNoteFiles lists only the note files of one agent.
func HandoffNoteFiles(home, agent string) ([]string, error) {
	dir := AgentDir(home, agent)
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && IsHandoffNote(entry.Name()) {
			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}
	return files, nil
}

// RemoveHandoffNotes removes an agent's per-ask notes after its session is gone or before a reused seat starts.
func RemoveHandoffNotes(home, agent string) error {
	files, err := HandoffNoteFiles(home, agent)
	if err != nil {
		return err
	}
	for _, file := range files {
		if err := os.Remove(file); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

// HandoffArchiveDir keeps each handoff record an agent was handed with its note in it, one timestamped file per record.
func HandoffArchiveDir(home, agent string) string {
	return filepath.Join(AgentDir(home, agent), "handoffs")
}

// StrayHandoffFile is where a session in a dangling terminal of the agent writes its handoff before the terminal is closed.
func StrayHandoffFile(home, agent string, pid int) string {
	return filepath.Join(AgentDir(home, agent), fmt.Sprintf("handoff-%d.md", pid))
}

// ListAccounts is the accounts, by name: each row whose folder is there. A table that cannot be read lists none.
func ListAccounts(home string) []string {
	d, err := store.SharedIfThere(DBFile(home))
	if d == nil || err != nil {
		return []string{}
	}
	rows, err := d.Query("SELECT name, id, folder FROM accounts ORDER BY name")
	if err != nil {
		return []string{}
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var name, folder string
		var id int64
		if rows.Scan(&name, &id, &folder) != nil {
			return []string{}
		}
		if isDir(filepath.Join(home, "accounts", FolderOf(id, folder))) {
			out = append(out, name)
		}
	}
	if rows.Err() != nil {
		return []string{}
	}
	return out
}

// Removing is whether the account is mid-removal: nothing is started on an account about to go.
func Removing(home, acct string) bool {
	_, err := os.Stat(filepath.Join(AccountDir(home, acct), ".removing"))
	return err == nil
}

// ListAgents is the registered agents: a row of the agents table, by name. A listing that cannot be read is an empty one; a caller
// that must tell the two apart uses ReadAgents.
func ListAgents(home string) []string {
	out, _ := ReadAgents(home)
	if out == nil {
		return []string{}
	}
	return out
}

// ListOrder is the order agents are listed in, of agents a joined to their workspaces w: by workspace, its lead first, then by name.
const ListOrder = "ORDER BY w.name, COALESCE(w.lead = a.id, 0) DESC, a.name"

// ReadAgents is ListAgents with the read errors: each agent's key, by workspace, its lead first. A home with no database yet has no
// agents.
func ReadAgents(home string) ([]string, error) {
	d, err := store.SharedIfThere(DBFile(home))
	if d == nil {
		return []string{}, err
	}
	rows, err := d.Query(`SELECT 'a' || a.id FROM agents a JOIN workspaces w ON w.id = a.workspace ` + ListOrder)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		out = append(out, n)
	}
	return out, rows.Err()
}

// HlExe is the command a hook or launch line should call hl with: HANDLINE_BIN, else the first of Commands on PATH, else the hl
// beside the running binary, else ~/.local/bin/hl. A daemon started at login has no shell PATH, and a line typed into a terminal
// that lacks hl on its own PATH would otherwise fail with "command not found".
func HlExe() string {
	if v, ok := Getenv("BIN"); ok && v != "" {
		return v
	}
	for _, c := range Commands {
		if p, err := exec.LookPath(c); err == nil {
			return p
		}
	}
	var places []string
	if self, err := os.Executable(); err == nil {
		places = append(places, filepath.Join(filepath.Dir(self), "hl"))
	}
	if home, err := os.UserHomeDir(); err == nil {
		places = append(places, filepath.Join(home, ".local", "bin", "hl"))
	}
	for _, p := range places {
		if st, err := os.Stat(p); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return p
		}
	}
	return ""
}
