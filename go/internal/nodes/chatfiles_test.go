package nodes

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/handline/handline/go/agentctl/holder"
	"github.com/handline/handline/go/internal/chatrelay"
	"github.com/handline/handline/go/internal/homefiles"
	"github.com/handline/handline/go/kit/paths"
	"github.com/handline/handline/go/protocol/rpc"
)

type chatTestRunners struct{ *Registry }

func TestCollectNamedReportsUnavailableAttachments(t *testing.T) {
	home := t.TempDir()
	r := registry(t)
	r.Home = home
	dir := filepath.Join(home, "attachments")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	good := filepath.Join(dir, "good.png")
	if err := os.WriteFile(good, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "link.png")
	if err := os.Symlink(good, link); err != nil {
		t.Fatal(err)
	}
	missing := filepath.Join(dir, "missing.png")
	dirLink := filepath.Join(dir, "linked-dir")
	if err := os.Symlink(dir, dirLink); err != nil {
		t.Fatal(err)
	}
	nested := filepath.Join(dirLink, "good.png")
	files, unavailable, err := r.collectNamed([]string{good, missing, link, nested})
	if len(files) != 1 || files[0].Path != filepath.Join("attachments", "good.png") {
		t.Fatalf("available files: %v", files)
	}
	if err != nil || len(unavailable) != 3 || unavailable[0] != missing || unavailable[1] != link || unavailable[2] != nested {
		t.Fatalf("unavailable files: %v, %v", unavailable, err)
	}
	folder := filepath.Join(dir, "folder")
	if err := os.Mkdir(folder, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "one"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "two"), []byte("file"), 0600); err != nil {
		t.Fatal(err)
	}
	files, unavailable, err = r.collectNamed([]string{folder, filepath.Join(good, "child")})
	if err != nil || len(files) != 2 || len(unavailable) != 1 {
		t.Fatalf("folder and inaccessible child: %v, %v, %v", files, unavailable, err)
	}
	prefix := filepath.Join(dir, "a")
	marked := r.markUnavailable(prefix+" "+prefix+"bc "+prefix, []string{prefix}).(string)
	want := "[attachment unavailable: " + prefix + "] " + prefix + "bc [attachment unavailable: " + prefix + "]"
	if marked != want {
		t.Fatalf("marked %q, want %q", marked, want)
	}
}

func (r chatTestRunners) Linked() []string { return []string{"n1"} }
func (r chatTestRunners) SessionsOn(string) (map[string]string, error) {
	return map[string]string{"bob": "bob"}, nil
}

func TestChatAttachmentsArriveBeforeTheLineAndRetryAfterSendFailure(t *testing.T) {
	master, err := os.MkdirTemp("", "chat-master")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(master) })
	runner := t.TempDir()
	r := registry(t)
	r.Home = master
	image := filepath.Join(master, "attachments", "image.png")
	if err := os.MkdirAll(filepath.Dir(image), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(image, []byte("image"), 0600); err != nil {
		t.Fatal(err)
	}

	server := rpc.NewServer(noAuth{}, "abc1234", 7, "local", t.Logf)
	captured := make(chan *rpc.Conn, 1)
	server.Register("test.capture", rpc.Method{Role: "anonymous", Handler: func(c *rpc.Conn, _ map[string]any) (any, error) {
		captured <- c.Root()
		return map[string]any{}, nil
	}})
	server.Register("test.launch", rpc.Method{Role: "anonymous", Handler: r.launch})
	var fail atomic.Bool
	var writes atomic.Int32
	client, remote := net.Pipe()
	go func() { server.Serve(rpc.NewLineTransport(remote), 0); remote.Close() }()
	link := rpc.NewLink(rpc.NewLineTransport(client), func(method string, p map[string]any) (any, error) {
		switch method {
		case "runner.home":
			return map[string]any{"home": runner}, nil
		case "runner.chat.list":
			return map[string]any{"holders": []any{filepath.Base(paths.ChatSocket("", "bob"))}}, nil
		case "runner.files":
			if fail.Load() {
				return nil, errors.New("link unavailable")
			}
			files, err := homefiles.FromWire(p["files"])
			if err != nil {
				return nil, err
			}
			return map[string]any{}, homefiles.Apply(runner, files, nil)
		case "runner.chat.write", "runner.chat.write_bound":
			var line map[string]any
			if err := json.Unmarshal([]byte(p["line"].(string)), &line); err != nil {
				return nil, err
			}
			message := line["text"].(string)
			path := strings.TrimSuffix(message, "\nnext")
			if strings.Contains(message, "attachment unavailable:") {
				path = strings.SplitN(message, " ", 2)[0]
			}
			data, err := os.ReadFile(path)
			if err != nil || string(data) != "image" {
				return nil, errors.New("attachment absent when line arrived")
			}
			writes.Add(1)
			return map[string]any{"accepted": true}, nil
		}
		return map[string]any{}, nil
	})
	go func() { _ = link.Run(time.Minute) }()
	t.Cleanup(func() { client.Close() })
	for _, call := range []string{"hello", "test.capture"} {
		if _, err := link.Call(call, map[string]any{"client": "t/1", "protocol": 1, "key": "founder"}, 5*time.Second); err != nil {
			t.Fatal(err)
		}
	}
	r.links["n1"] = <-captured
	relays := &chatrelay.Relays{Home: master, Runners: chatTestRunners{r}}
	relays.Sync()
	socket := paths.ChatSocket(master, "bob")
	line, err := json.Marshal(map[string]any{"text": image + "\nnext"})
	if err != nil {
		t.Fatal(err)
	}
	checkMissingChatAttachment(t, socket, image, master, &writes)
	fail.Store(true)
	if err := holder.Write(socket, line); err == nil {
		t.Fatal("send failure accepted the line")
	}
	if writes.Load() != 1 {
		t.Fatal("line written despite send failure")
	}
	checkFailedForwardedAnswer(t, r, runner, image)
	fail.Store(false)
	if err := holder.Write(socket, line); err != nil {
		t.Fatal(err)
	}
	if writes.Load() != 2 {
		t.Fatal("line not delivered on retry")
	}
	fail.Store(true)
	if err := holder.WriteTo(socket, "instance", line); err == nil || errors.Is(err, holder.ErrUnsettled) {
		t.Fatalf("bound send failure: %v", err)
	}
	if writes.Load() != 2 {
		t.Fatal("bound line written despite send failure")
	}
	fail.Store(false)
	if err := holder.WriteTo(socket, "instance", line); err != nil {
		t.Fatal(err)
	}
	if writes.Load() != 3 {
		t.Fatal("bound line not delivered on retry")
	}
	answer := r.answerFor("n1", runner, map[string]any{"text": image + " " + filepath.Join(master, "attachments", "missing.png")}).(map[string]any)
	answerText := answer["text"].(string)
	if !strings.Contains(answerText, "[attachment unavailable: "+filepath.Join(runner, "attachments", "missing.png")+"]") {
		t.Fatalf("answer does not report unavailable attachment: %s", answerText)
	}
	checkLaunchAttachments(t, r, link, master, runner, image)
	t.Run("unreadable launch attachment", func(t *testing.T) {
		checkUnreadableLaunch(t, r, link, runner, image)
	})
}

func checkMissingChatAttachment(t *testing.T, socket, image, master string, writes *atomic.Int32) {
	t.Helper()
	line, err := json.Marshal(map[string]any{"text": image + " " + filepath.Join(master, "attachments", "missing.png")})
	if err != nil {
		t.Fatal(err)
	}
	if err := holder.Write(socket, line); err != nil {
		t.Fatalf("missing attachment: %v", err)
	}
	if writes.Load() != 1 {
		t.Fatal("line with missing attachment not delivered")
	}
}

func checkFailedForwardedAnswer(t *testing.T, r *Registry, runner, image string) {
	t.Helper()
	runnerImage := filepath.Join(runner, "attachments", "image.png")
	if err := os.WriteFile(runnerImage, []byte("stale"), 0600); err != nil {
		t.Fatal(err)
	}
	answer := r.answerFor("n1", runner, map[string]any{"text": image}).(map[string]any)["text"].(string)
	if !strings.Contains(answer, "[attachment unavailable: "+runnerImage+"]") {
		t.Fatalf("failed transfer exposed a stale runner file: %s", answer)
	}
}

func checkUnreadableLaunch(t *testing.T, r *Registry, link *rpc.Link, runner, image string) {
	t.Helper()
	if err := os.Chmod(image, 0000); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = os.Chmod(image, 0600) }()
	if _, err := os.ReadFile(image); err == nil {
		t.Skip("this user can read a file without permission bits")
	}
	r.Launch = func(_, _ string, _ map[string]any) (*Launched, error) {
		return &Launched{Argv: []string{"tool", image}}, nil
	}
	launch, err := link.Call("test.launch", map[string]any{"agent": "bob"}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	argv := launch["argv"].([]any)
	runnerImage := filepath.Join(runner, "attachments", "image.png")
	if !strings.Contains(argv[1].(string), "[attachment unavailable: "+runnerImage+"]") {
		t.Fatalf("failed collection exposed a stale runner file: %v", argv)
	}
}

func checkLaunchAttachments(t *testing.T, r *Registry, link *rpc.Link, master, runner, image string) {
	t.Helper()
	missing := filepath.Join(master, "attachments", "missing.png")
	init, err := json.Marshal(map[string]any{"text": image + "\n" + missing})
	if err != nil {
		t.Fatal(err)
	}
	r.Launch = func(_, _ string, _ map[string]any) (*Launched, error) {
		return &Launched{Argv: []string{"tool", missing}, Hold: &Hold{Init: []string{string(init)}}}, nil
	}
	launch, err := link.Call("test.launch", map[string]any{"agent": "bob"}, 5*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	argv := launch["argv"].([]any)
	if !strings.Contains(argv[1].(string), "attachment unavailable:") {
		t.Fatalf("launch argv: %v", argv)
	}
	hold := launch["hold"].(map[string]any)
	var initLine map[string]any
	if err := json.Unmarshal([]byte(hold["init"].([]any)[0].(string)), &initLine); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(initLine["text"].(string), "[attachment unavailable: "+filepath.Join(runner, "attachments", "missing.png")+"]") {
		t.Fatalf("launch prompt: %v", initLine)
	}
}
