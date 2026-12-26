package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/pairsock/pairsocktest"
	"github.com/handline/handline/go/protocol/rpc"
)

// rig is a built hl at <root>/go/hl beside <root>/bin, and a home.
// ctl, once daemon serves, is the socket each run inherits to reach it.
type rig struct {
	t              *testing.T
	root, home, hl string
	ctl            *os.File
	pane           bool // run hl on a terminal that is a pane of this home's tmux server
}

var built struct {
	once sync.Once
	bin  string
	err  error
}

// TestMain removes the hl the rigs share once every test has run with it.
func TestMain(m *testing.M) {
	code := m.Run()
	if built.bin != "" {
		os.RemoveAll(filepath.Dir(built.bin))
	}
	os.Exit(code)
}

func newRig(t *testing.T) *rig {
	t.Helper()
	root, err := os.MkdirTemp("", "hl")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	built.once.Do(func() {
		dir, err := os.MkdirTemp("", "hlbin")
		if err != nil {
			built.err = err
			return
		}
		built.bin = filepath.Join(dir, "hl")
		if out, err := exec.Command("go", "build", "-o", built.bin, ".").CombinedOutput(); err != nil {
			built.err = fmt.Errorf("go build: %v\n%s", err, out)
		}
	})
	if built.err != nil {
		t.Fatal(built.err)
	}
	r := &rig{t: t, root: root, home: filepath.Join(root, "h"), hl: filepath.Join(root, "go", "hl")}
	for _, d := range []string{r.home, filepath.Join(root, "go"), filepath.Join(root, "bin")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	b, err := os.ReadFile(built.bin)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(r.hl, b, 0o755); err != nil {
		t.Fatal(err)
	}
	return r
}

// run is hl with args under env, nothing inherited but PATH: (stdout, stderr, exit code).
func (r *rig) run(env []string, args ...string) (string, string, int) {
	return r.runIn("", env, args...)
}

// runIn is run with stdin.
func (r *rig) runIn(stdin string, env []string, args ...string) (string, string, int) {
	cmd := exec.Command(r.hl, args...)
	cmd.Dir = r.root
	cmd.Stdin = strings.NewReader(stdin)
	if r.pane {
		master, slave, err := openPty()
		if err != nil {
			r.t.Fatal(err)
		}
		defer master.Close()
		defer slave.Close()
		cmd.Stdin = slave
		env = append([]string{"TMUX_PANE=%1", "TMUX=/tmp/tmux-0/" + paths.TmuxSocket(r.home) + ",1,0"}, env...)
	}
	cmd.Env = append([]string{"PATH=" + os.Getenv("PATH"), "HANDLINE_TEST_ROOT=" + r.root, "HANDLINE_HOME=" + r.home,
		"TZ=UTC"}, env...)
	if r.ctl != nil {
		cmd.ExtraFiles = []*os.File{r.ctl}
		cmd.Env = append(cmd.Env, "HANDLINE_DAEMON_FD=3")
	}
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	err := cmd.Run()
	code := 0
	if ee, ok := err.(*exec.ExitError); ok {
		code = ee.ExitCode()
	} else if err != nil {
		r.t.Fatal(err)
	}
	return out.String(), errb.String(), code
}

func TestAnUnknownCommandIsRefused(t *testing.T) {
	r := newRig(t)
	for _, args := range [][]string{{}, {"agents", "list"}, {"doctor"}} {
		_, errs, code := r.run(nil, args...)
		if code != 2 || !strings.Contains(errs, "commands:") {
			t.Errorf("%v: %q (exit %d)", args, errs, code)
		}
	}
}

func TestNoVerbTakesAnArgumentItDoesNotParse(t *testing.T) {
	r := newRig(t)
	for _, verb := range []string{"say", "task", "progress", "read", "inbox", "withdraw", "team", "propose", "device"} {
		out, errs, code := r.run(nil, verb, "--no-such-flag")
		if code != 2 || out != "" || !strings.Contains(errs, "arguments not understood") {
			t.Errorf("%s: %q %q %d", verb, out, errs, code)
		}
	}
}

func TestProgressRefusesWhatItDoesNotParse(t *testing.T) {
	r := newRig(t)
	for _, args := range [][]string{{"progress", "--help"}, {"progress", "a", "b"}} {
		out, errs, code := r.run(nil, args...)
		if code != 2 || !strings.Contains(errs, "arguments not understood") {
			t.Errorf("%v: %q %q %d", args, out, errs, code)
		}
	}
}

func TestProgressNamesNoOneWithoutAnAgent(t *testing.T) {
	r := newRig(t)
	out, errs, code := r.run(nil, "progress", "x")
	if code != 1 || out != "" || errs != "cannot tell who is writing: HANDLINE_AGENT is unset\n" {
		t.Fatalf("%q %q %d", out, errs, code)
	}
}

// daemon answers the rig's runs over socketpairs, no socket file being bound: each method answers its result (an
// object, `{}` when none is given), or its error when the result starts with "error:" (a refusal by gate g with "error[g]:", an error of code c with
// "error{c}:"); a key
// "method:kind" answers only the calls with that kind. calls is
// every message received, hello included.
func (r *rig) daemon(results map[string]string) (calls func() []map[string]any) {
	ln := pairsocktest.NewListener()
	r.t.Cleanup(func() { ln.Close() })
	ctl, err := ln.Control()
	if err != nil {
		r.t.Fatal(err)
	}
	r.ctl = ctl
	var mu sync.Mutex
	var got []map[string]any
	dropped := map[string]bool{} // "drop then <result>": the first such call's connection closes with no reply, as a daemon restart does
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			sc := bufio.NewScanner(conn)
			for sc.Scan() {
				var m map[string]any
				_ = json.Unmarshal(sc.Bytes(), &m)
				mu.Lock()
				got = append(got, m)
				mu.Unlock()
				id, _ := json.Marshal(m["id"])
				result, _ := m["method"].(string)
				if params, _ := m["params"].(map[string]any); params != nil { // "lease.take:browser" answers that kind's ask only
					if kind, _ := params["kind"].(string); kind != "" {
						if _, ok := results[result+":"+kind]; ok {
							result += ":" + kind
						}
					}
				}
				answer := `"result":{}`
				res, ok := results[result]
				if method, _ := m["method"].(string); !hasRequestID(m) && isWrite(method) {
					r.t.Errorf("%s sent with no request_id: the daemon refuses a write without one", method)
					res, ok = "error:"+method+" is a write: it takes a request_id", true
				}
				if then, drop := strings.CutPrefix(res, "drop then "); ok && drop {
					if !dropped[result] {
						dropped[result] = true
						break
					}
					res = then
				}
				for ok && strings.HasPrefix(res, "notice ") { // "notice <json>\n" lines go before the answer, as a streaming call's do
					line, rest, _ := strings.Cut(strings.TrimPrefix(res, "notice "), "\n")
					_, _ = conn.Write([]byte(line + "\n"))
					res = rest
				}
				if rest, coded := strings.CutPrefix(res, "error{"); ok && coded {
					code, msg, _ := strings.Cut(rest, "}:")
					answer = `"error":{"code":-32000,"message":` + strconv.Quote(msg) + `,"data":{"code":` + strconv.Quote(code) + `}}`
				} else if ok && strings.HasPrefix(res, "error:") {
					answer = `"error":{"code":-32000,"message":` + strconv.Quote(res[6:]) + `,"data":{"code":"refused"}}`
				} else if rest, refused := strings.CutPrefix(res, "error["); ok && refused {
					gate, msg, _ := strings.Cut(rest, "]:")
					answer = `"error":{"code":-32001,"message":` + strconv.Quote(msg) + `,"data":{"code":"refused","gate":` + strconv.Quote(gate) + `}}`
				} else if ok {
					var flat bytes.Buffer
					if err := json.Compact(&flat, []byte(res)); err != nil {
						panic(err)
					}
					answer = `"result":` + flat.String()
				}
				conn.Write([]byte(`{"jsonrpc":"2.0","id":` + string(id) + `,` + answer + "}\n"))
			}
			conn.Close()
		}
	}()
	return func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		var out []map[string]any
		for _, m := range got {
			if m["method"] != "hello" {
				out = append(out, m)
			}
		}
		return out
	}
}

func isWrite(method string) bool {
	sp, known := rpc.Spec(method)
	return known && sp.Write
}

func hasRequestID(m map[string]any) bool {
	params, _ := m["params"].(map[string]any)
	rid, _ := params["request_id"].(string)
	return rid != ""
}

func TestProgressWritesAndShowsTheNoteThroughTheDaemon(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"task.progress": `{"said":"progress kept on #7"}`,
		"progress.get": `{"note":"done: a\u001b[31m"}`})
	agent := []string{"HANDLINE_AGENT=a.one"}
	if out, errs, code := r.run(agent, "progress", "done: a"); code != 0 || out != "progress kept on #7\n" || errs != "" {
		t.Fatalf("write: %q %q %d", out, errs, code)
	}
	if out, _, code := r.run(agent, "progress"); code != 0 || out != "done: a\n" {
		t.Fatalf("show: %q %d", out, code)
	}
	got := calls()
	if len(got) != 2 || got[0]["method"] != "task.progress" || got[1]["method"] != "progress.get" {
		t.Fatalf("calls %v", got)
	}
	if p := got[0]["params"].(map[string]any); p["note"] != "done: a" || p["request_id"] == nil {
		t.Fatalf("params %v", p)
	}
}

// A refused command line says what is wrong with it, then the verb's form and an example.
func TestARefusalSaysWhatIsWrongAndShowsTheForm(t *testing.T) {
	r := newRig(t)
	for _, c := range []struct {
		args []string
		want []string
	}{
		{[]string{"propose", "retire", "old.agent"}, []string{"(--why is missing", "usage: hl propose retire <agent> --why", "e.g.   hl propose retire"}},
		{[]string{"task", "new", "-x", "1h", "t"}, []string{"(unknown option -x)", "usage: hl task new --assign"}},
		{[]string{"task", "handoff", "T3", "b.two", "n", "--fresh-eyes", "a.md"}, []string{"(unknown option --fresh-eyes)"}},
		{[]string{"task", "new", "--assign", "a", "-t", "soon", "t"}, []string{`(--timeout is a span like 30m or 2h, not "soon")`}},
		{[]string{"task", "show", "12"}, []string{`("12" is not a task: T<n>)`, "usage: hl task show T<n>"}},
		{[]string{"say", "bob", "two", "words"}, []string{"(too many words", "usage: hl say <target>"}},
		{[]string{"inbox", "--timeout"}, []string{"(--timeout needs a value after it)"}},
	} {
		_, errs, code := r.run(asAgent, c.args...)
		for _, w := range c.want {
			if code != 2 || !strings.Contains(errs, w) {
				t.Errorf("%v: %d %q, want %q", c.args, code, errs, w)
			}
		}
	}
}

// Every verb, and every task and propose subverb, has a form to show when its arguments are refused.
func TestEveryVerbHasAUsage(t *testing.T) {
	for verb := range commands {
		if _, ok := usages[verb]; !ok {
			t.Errorf("no usage for %s", verb)
		}
	}
	subs := []string{"add", "retire", "rename", "workspace", "context", "schedule", "list", "withdraw"}
	for sub := range taskCmds {
		subs = append(subs, "task "+sub)
	}
	for _, s := range subs {
		key := s
		if !strings.HasPrefix(s, "task ") {
			key = "propose " + s
		}
		if _, ok := usages[key]; !ok {
			t.Errorf("no usage for %s", key)
		}
	}
}

func TestProgressSendsAStepCountWithTheNote(t *testing.T) {
	r := newRig(t)
	calls := r.daemon(map[string]string{"task.progress": `{"said":"kept"}`})
	agent := []string{"HANDLINE_AGENT=a.one"}
	if out, errs, code := r.run(agent, "progress", "--done", "3", "--of", "5", "wiring the gate"); code != 0 || out != "kept\n" {
		t.Fatalf("write: %q %q %d", out, errs, code)
	}
	if p := calls()[0]["params"].(map[string]any); p["note"] != "wiring the gate" || p["done"] != float64(3) || p["total"] != float64(5) {
		t.Fatalf("params %v", p)
	}
	for _, args := range [][]string{{"--done", "3", "x"}, {"--of", "5", "x"}, {"--done", "a", "--of", "5", "x"}, {"--done", "3", "--of", "5"},
		{"--done", "-1", "--of", "5", "x"}, {"--done", "1", "--done", "2", "--of", "5", "x"}, {"x", "--done"}} {
		if _, errs, code := r.run(agent, append([]string{"progress"}, args...)...); code == 0 || !strings.Contains(errs, "usage: hl progress") {
			t.Errorf("%v: %d %q", args, code, errs)
		}
	}
}
