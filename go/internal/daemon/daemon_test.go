package daemon

import (
	"bufio"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/handline/handline/go/internal/nodes"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/taskboard/supervisor"
)

type fakeAuth struct {
	agent, key string
	sessions   error  // what SessionsReadable says
	home       string // set by start: agent is a name as teamtest names it, and the session is its key there
}

func (f fakeAuth) AgentOf(pid int) string {
	if f.agent == "" || f.home == "" {
		return f.agent
	}
	return paths.WhoKey(f.home, f.agent)
}
func (f fakeAuth) SessionsReadable() error      { return f.sessions }
func (f fakeAuth) FounderKeyOK(key string) bool { return f.key != "" && key == f.key }

func start(t *testing.T, a fakeAuth, listen string) *Daemon {
	t.Helper()
	dir, err := os.MkdirTemp("", "hl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	a.home = dir
	d, err := Start(Config{Home: dir, DBFile: filepath.Join(dir, "db.sqlite"), SocketFile: filepath.Join(dir, "d.sock"),
		Listen: listen + "", Auth: a})
	if err != nil {
		if strings.Contains(err.Error(), "operation not permitted") {
			t.Skipf("this environment will not bind a socket: %v", err)
		}
		t.Fatal(err)
	}
	t.Cleanup(d.Close)
	return d
}

type client struct {
	c net.Conn
	r *bufio.Reader
}

// hangWait bounds a wait for what must come: only a hang reaches it, so a loaded machine's slow answer still passes.
const hangWait = 2 * time.Minute

func dial(t *testing.T, d *Daemon) *client {
	t.Helper()
	c, err := net.Dial("unix", d.cfg.SocketFile)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return &client{c, bufio.NewReader(c)}
}

func (c *client) raw(t *testing.T, line string) map[string]any {
	t.Helper()
	c.c.SetDeadline(time.Now().Add(hangWait))
	if _, err := c.c.Write([]byte(line + "\n")); err != nil {
		t.Fatal(err)
	}
	return c.read(t)
}

func (c *client) read(t *testing.T) map[string]any {
	t.Helper()
	b, err := c.r.ReadBytes('\n')
	if err != nil {
		t.Fatalf("no reply: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

func errOf(t *testing.T, m map[string]any) (int, string) {
	t.Helper()
	e, ok := m["error"].(map[string]any)
	if !ok {
		t.Fatalf("no error in %v", m)
	}
	return int(e["code"].(float64)), e["data"].(map[string]any)["code"].(string)
}

const hello = `{"jsonrpc":"2.0","id":1,"method":"hello","params":{"client":"t/1","protocol":1}}`

func TestSocketIsPrivateAndAStaleOneIsReplaced(t *testing.T) {
	t.Parallel()
	d := start(t, fakeAuth{}, "")
	st, err := os.Stat(d.cfg.SocketFile)
	if err != nil || st.Mode().Perm() != 0o600 {
		t.Fatalf("%v %v", st, err)
	}
	if _, err := Start(Config{Home: d.cfg.Home, DBFile: d.cfg.DBFile, SocketFile: d.cfg.SocketFile, Auth: fakeAuth{}}); err == nil {
		t.Fatal("a second daemon took a live socket")
	}
	d.Close()
	os.WriteFile(d.cfg.SocketFile, nil, 0o600) // a stale file where the socket was
	d2, err := Start(Config{Home: d.cfg.Home, DBFile: d.cfg.DBFile, SocketFile: d.cfg.SocketFile, Auth: fakeAuth{}})
	if err != nil {
		t.Fatal(err)
	}
	d2.Close()
}

func sha256hex(b []byte) string {
	s := sha256.Sum256(b)
	return hex.EncodeToString(s[:])
}

// Close calls BeforeClose while the database is still open: a heal step still running off the tick writes to it.
func TestCloseWaitsForBeforeCloseBeforeTheDatabaseCloses(t *testing.T) {
	t.Parallel()
	home := t.TempDir()
	var opened *sql.DB
	var pingErr error
	called := false
	d, err := Start(Config{Home: home, DBFile: filepath.Join(home, "db.sqlite"), Auth: fakeAuth{}, Log: t.Logf,
		OnOpen:      func(db *sql.DB, _ *supervisor.Env, _ *nodes.Registry) { opened = db },
		BeforeClose: func() { called, pingErr = true, opened.Ping() }})
	if err != nil {
		t.Fatal(err)
	}
	d.Close()
	if !called || pingErr != nil {
		t.Fatalf("BeforeClose called %v, the database open then: %v", called, pingErr)
	}
}
