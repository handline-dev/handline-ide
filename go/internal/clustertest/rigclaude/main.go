// Command rigclaude is the stand-in claude of the two-device rig. It keeps each conversation under its own config folder and refuses a
// --resume of one it does not have, opens a session the way the real CLI does (a record with a peer inbox socket and key, a transcript
// under projects/), tells the daemon through its hooks, takes the messages the daemon sends through the inbox and the ones typed at it,
// and runs what a row asks of the session. What it did is in files beside its log folder, one set per agent:
// <agent>.starts and <agent>.pids (one line a start), <agent>.got (each message taken, once per line) and <agent>.out.
package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"
)

var (
	agent    = os.Getenv("HANDLINE_AGENT")
	config   = os.Getenv("CLAUDE_CONFIG_DIR")
	logDir   = os.Getenv("RIG_LOG")
	hl       = os.Getenv("RIG_HL")
	holdTurn bool
)

func appendLine(name, line string) {
	f, err := os.OpenFile(filepath.Join(logDir, agent+"."+name), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err == nil {
		fmt.Fprintln(f, strings.Join(strings.Fields(line), " "))
		f.Close()
	}
}

func has(name string) bool {
	_, err := os.Stat(filepath.Join(logDir, agent+"."+name))
	return err == nil
}

type session struct {
	id, transcript string
	mu             sync.Mutex
}

// hook sends the daemon one hook event of this session, as the real CLI's hook command does.
func (s *session) hook(event, prompt string) {
	body, _ := json.Marshal(map[string]string{"session_id": s.id, "transcript_path": s.transcript, "prompt": prompt})
	cmd := exec.CommandContext(context.Background(), hl, "hook", event)
	cmd.Stdin = strings.NewReader(string(body))
	_ = cmd.Run()
}

// record appends one transcript line: a message of kind origin taken in, or "" for the person's own typing.
func (s *session) record(origin, content string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.OpenFile(s.transcript, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	line := map[string]any{"type": "user", "message": map[string]any{"role": "user", "content": content}, "timestamp": time.Now().UTC().Format(time.RFC3339Nano)}
	if origin != "" {
		line["origin"] = map[string]string{"kind": origin}
	}
	b, _ := json.Marshal(line)
	fmt.Fprintln(f, string(b))
}

func (s *session) status(status string) {
	b, _ := json.Marshal(map[string]any{"pid": os.Getpid(), "sessionId": s.id, "cwd": mustGetwd(), "version": "2.1.0", "peerProtocol": 1,
		"messagingSocketPath": s.socket(), "status": status, "updatedAt": time.Now().UnixMilli(), "startedAt": started})
	_ = os.WriteFile(filepath.Join(config, "sessions", fmt.Sprint(os.Getpid(), ".json")), b, 0o644)
}

var started = time.Now().UnixMilli()

func (s *session) socket() string {
	return filepath.Join(os.TempDir(), fmt.Sprintf("rig%d.sock", os.Getpid()))
}

func mustGetwd() string { d, _ := os.Getwd(); return d }

// took is a message the session takes in: a turn that ends at once.
const launchPrompt, deliveredMessage = true, false

func (s *session) took(origin, content string, launch bool) {
	appendLine("got", content)
	if file, err := os.OpenFile(filepath.Join(logDir, agent+".received"), os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644); err == nil {
		line, _ := json.Marshal(struct {
			Session string `json:"session"`
			Origin  string `json:"origin"`
			Launch  bool   `json:"launch"`
			Content string `json:"content"`
		}{s.id, origin, launch, content})
		_, _ = file.Write(append(line, '\n'))
		_ = file.Close()
	}
	s.status("busy")
	s.record(origin, content)
	s.hook("UserPromptSubmit", content)
	const handoffAsk = "Write your handoff to "
	if start := strings.Index(content, handoffAsk); start >= 0 {
		if path, _, found := strings.Cut(content[start+len(handoffAsk):], " now, while your prompt cache is warm"); found {
			_ = os.MkdirAll(filepath.Dir(path), 0o700)
			note := "nothing\n"
			if has("write-note") {
				note = "runner handoff marker"
			}
			_ = os.WriteFile(path, []byte(note), 0o600)
		}
	}
	s.endTurn()
}

func (s *session) endTurn() {
	if !holdTurn {
		s.status("idle")
		s.hook("Stop", "")
	}
}

// inbox serves the peer inbox: an auth line with the key, then one user line each connection.
func (s *session) inbox(key string) {
	_ = os.Remove(s.socket())
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "unix", s.socket())
	if err != nil {
		return
	}
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		go func() {
			defer conn.Close()
			r := bufio.NewReader(conn)
			var auth struct{ Token string }
			line, _ := r.ReadBytes('\n')
			if json.Unmarshal(line, &auth) != nil || auth.Token != key {
				return
			}
			line, _ = r.ReadBytes('\n')
			var msg struct {
				Message struct{ Content string }
			}
			if json.Unmarshal(line, &msg) == nil && msg.Message.Content != "" {
				s.took("peer", msg.Message.Content, deliveredMessage)
			}
		}()
	}
}

// afterDashes is the prompt a launch gives the CLI: what follows "--".
func afterDashes(args []string) string {
	for i, a := range args {
		if a == "--" {
			return strings.Join(args[i+1:], " ")
		}
	}
	return ""
}

var readRE = regexp.MustCompile("`(hl (?:read msg_[0-9a-f]+|task show T[0-9]+))`")

var taskRE = regexp.MustCompile(`T[0-9]+`)

func main() {
	args := os.Args[1:]
	if len(args) > 0 && args[0] == "--version" {
		version, err := os.ReadFile(filepath.Join(os.Getenv("HOME"), "cli-version"))
		if err != nil {
			version = []byte("2.1.0")
		}
		fmt.Println(strings.TrimSpace(string(version)) + " (Claude Code)")
		return
	}
	if agent == "" || logDir == "" {
		os.Exit(1)
	}
	restore := terminalLines()
	defer restore()
	holdTurn = has("hold-turn")
	_ = os.MkdirAll(logDir, 0o755)
	appendLine("pids", fmt.Sprint(os.Getpid())) // what the rig counts the live CLIs by: a killed one writes nothing on its way out
	appendLine("starts", config+" "+strings.Join(args, " "))
	end := func() { _ = os.Remove((&session{}).socket()) }
	defer end()
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, syscall.SIGTERM, syscall.SIGHUP)
	go func() { <-sig; end(); restore(); os.Exit(143) }()
	if has("dies") {
		fmt.Fprintln(os.Stderr, "rigclaude: dying at start, as asked")
		end()
		restore()
		os.Exit(1)
	}
	conv := filepath.Join(config, "conversations")
	_ = os.MkdirAll(conv, 0o755)
	_ = os.MkdirAll(filepath.Join(config, "sessions"), 0o755)
	id := ""
	for i, a := range args {
		switch {
		case a == "--resume" && i+1 < len(args):
			id = args[i+1]
		case strings.HasPrefix(a, "--resume="):
			id = strings.TrimPrefix(a, "--resume=")
		}
	}
	if id != "" {
		if _, err := os.Stat(filepath.Join(conv, id)); err != nil {
			fmt.Fprintln(os.Stderr, "No conversation found with session ID: "+id)
			end()
			restore()
			os.Exit(1)
		}
	} else {
		id = fmt.Sprintf("s-%s-%d", agent, os.Getpid())
		_ = os.WriteFile(filepath.Join(conv, id), nil, 0o644)
	}
	s := &session{id: id, transcript: filepath.Join(config, "projects", "rig", id+".jsonl")}
	appendLine("conversations", id)
	_ = os.MkdirAll(filepath.Dir(s.transcript), 0o755)
	key := fmt.Sprintf("key-%d", os.Getpid())
	_ = os.WriteFile(filepath.Join(config, "sessions", fmt.Sprintf("%d.rig.key", os.Getpid())), []byte(key), 0o600)
	fmt.Print(strings.Repeat("\n", 80) + "────────────\n❯ \n────────────\n  ? for shortcuts") // the empty composer a person would see
	s.status("busy")
	go s.inbox(key)
	s.hook("SessionStart", "")
	switch prompt := afterDashes(args); {
	case prompt != "": // the launch prompt is the session's first turn
		s.took("human", prompt, launchPrompt)
	default:
		s.hook("UserPromptSubmit", "")
		s.endTurn()
	}
	prompt := afterDashes(args)
	for _, m := range readRE.FindAllStringSubmatch(prompt, -1) { // what the prompt tells it to read, as an agent does
		out, _ := exec.CommandContext(context.Background(), hl, strings.Fields(m[1])[1:]...).CombinedOutput()
		appendLine("said", m[1]+": "+string(out))
	}
	if n := taskRE.FindString(strings.Join(args, " ")); n != "" && !holdTurn && !has("no-auto-start") { // the open task the prompt names, taken as an agent does
		out, _ := exec.CommandContext(context.Background(), hl, "task", "start", n).CombinedOutput()
		appendLine("said", string(out))
	}
	appendLine("ready", id)
	go func() { // what a row asks this session to run
		run := filepath.Join(logDir, agent+".run")
		for range time.Tick(time.Second) {
			if os.Rename(run, run+"ning") != nil {
				continue
			}
			s.status("busy") // running it is a turn: it ends with a Stop, and what waited for the turn's end comes then
			s.hook("UserPromptSubmit", "")
			cmd := exec.CommandContext(context.Background(), "sh", run+"ning")
			cmd.Env = append(os.Environ(), "PATH="+filepath.Dir(hl)+":"+os.Getenv("PATH"))
			out, err := cmd.CombinedOutput()
			rc := 0
			if err != nil {
				rc = 1
				var ee *exec.ExitError
				if errors.As(err, &ee) {
					rc = ee.ExitCode()
				}
			}
			_ = os.WriteFile(filepath.Join(logDir, agent+".out"), []byte(fmt.Sprintf("ran under %s\n%s\nrc=%d\n", config, out, rc)), 0o644)
			_ = os.Remove(run + "ning")
			s.endTurn()
		}
	}()
	in := bufio.NewScanner(os.Stdin) // what is typed at the terminal
	in.Buffer(make([]byte, 1<<20), 1<<20)
	for in.Scan() {
		if line := strings.TrimSpace(in.Text()); line != "" {
			s.took("human", line, deliveredMessage)
		}
	}
}
