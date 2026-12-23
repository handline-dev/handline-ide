package opencode

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
	"time"
)

type lineSource bool

const (
	fromHolder lineSource = false
	fromChild  lineSource = true
)

// Bridge runs one ACP session and translates between it and the holder's line protocol.
func Bridge(input io.Reader, output io.Writer, executable, resume string) error {
	return bridgeCommand(input, output, exec.CommandContext(context.Background(), executable, "acp"), resume)
}

// BridgeCommand runs a prepared ACP command under the holder protocol.
func BridgeCommand(input io.Reader, output io.Writer, command *exec.Cmd, resume string) error {
	return bridgeCommand(input, output, command, resume)
}

func bridgeCommand(input io.Reader, output io.Writer, cmd *exec.Cmd, resume string) error {
	cmd.Stderr = os.Stderr
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	childIn, err := cmd.StdinPipe()
	if err != nil {
		return err
	}
	childOut, err := cmd.StdoutPipe()
	if err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	defer func() {
		childIn.Close()
		_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM)
		exited := make(chan struct{})
		go func() { _ = cmd.Wait(); close(exited) }()
		select {
		case <-exited:
		case <-time.After(3 * time.Second):
			_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-exited
		}
	}()
	bridge := &bridgeState{input: childIn, output: output, resume: resume, pending: map[int]bridgeRequest{}, asks: map[string]permissionRequest{}}
	bridge.mapper = newMapper(bridge.emit)
	if err := bridge.request("initialize", map[string]any{"protocolVersion": 1, "clientCapabilities": map[string]any{}}, bridgeRequest{kind: "initialize"}); err != nil {
		return err
	}
	type message struct {
		child bool
		line  []byte
		err   error
	}
	lines := make(chan message, 8)
	read := func(reader io.Reader, source lineSource) {
		child := source == fromChild
		scanner := bufio.NewScanner(reader)
		scanner.Buffer(make([]byte, 64<<10), 64<<20)
		for scanner.Scan() {
			lines <- message{child: child, line: append([]byte(nil), scanner.Bytes()...)}
		}
		lines <- message{child: child, err: scanner.Err()}
	}
	go read(input, fromHolder)
	go read(childOut, fromChild)
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stop()
	for {
		var item message
		select {
		case <-ctx.Done():
			return nil
		case item = <-lines:
		}
		if item.line == nil {
			if item.err != nil {
				return item.err
			}
			if item.child {
				return errors.New("opencode ACP ended")
			}
			return nil
		}
		value, err := decodeObject(item.line)
		if err != nil {
			if item.child {
				continue // a log line on the child's stdout is not an ACP frame
			}
			return err
		}
		if item.child {
			err = bridge.receive(value)
		} else {
			err = bridge.user(value)
		}
		if err != nil {
			return err
		}
	}
}

type bridgeRequest struct {
	kind, uuid, text string
	started          int64
}
type permissionRequest struct {
	id      any
	options map[string]string
}

type bridgeState struct {
	input       io.Writer
	output      io.Writer
	mapper      *mapper
	resume      string
	session     string
	model       string
	reportedUSD *float64
	next        int
	pending     map[int]bridgeRequest
	asks        map[string]permissionRequest
	active      string
	waiting     []map[string]any
	deferred    []bridgeRequest
}

func writeJSON(writer io.Writer, value any) error {
	line, err := json.Marshal(value)
	if err != nil {
		return err
	}
	_, err = writer.Write(append(line, '\n'))
	return err
}

func (b *bridgeState) emit(value any) error { return writeJSON(b.output, value) }

func (b *bridgeState) request(method string, params any, request bridgeRequest) error {
	b.next++
	b.pending[b.next] = request
	return writeJSON(b.input, map[string]any{"jsonrpc": "2.0", "id": b.next, "method": method, "params": params})
}

func (b *bridgeState) notify(method string, params any) error {
	return writeJSON(b.input, map[string]any{"jsonrpc": "2.0", "method": method, "params": params})
}

func prompt(text string) []any { return []any{map[string]any{"type": "text", "text": text}} }

func (b *bridgeState) user(value map[string]any) error {
	switch stringField(value, "type") {
	case "noop":
		return nil
	case "interrupt":
		return b.notify("session/cancel", map[string]any{"sessionId": b.session})
	case "answer":
		key := stringField(value, "request")
		ask, ok := b.asks[key]
		if !ok {
			return nil
		}
		delete(b.asks, key)
		choice := "reject_once"
		if allow, _ := value["allow"].(bool); allow {
			choice = "allow_once"
			if always, _ := value["always"].(bool); always {
				choice = "allow_always"
			}
		}
		option := ask.options[choice]
		if option == "" && choice == "allow_always" {
			option = ask.options["allow_once"]
		}
		if option == "" {
			return errors.New("permission option missing: " + choice)
		}
		return writeJSON(b.input, map[string]any{"jsonrpc": "2.0", "id": ask.id, "result": map[string]any{"outcome": map[string]any{"outcome": "selected", "optionId": option}}})
	case "user":
		uuid, text := stringField(value, "uuid"), stringField(value, "text")
		if b.session == "" {
			b.waiting = append(b.waiting, value)
			return nil
		}
		kind, method := "prompt", "session/prompt"
		if b.active != "" {
			kind, method = "steer", "_session/steering"
		} else {
			b.active = uuid
			b.reportedUSD = nil
			if err := b.emit(map[string]any{"type": "state", "state": "running"}); err != nil {
				return err
			}
		}
		if err := b.request(method, map[string]any{"sessionId": b.session, "prompt": prompt(text)}, bridgeRequest{kind: kind, uuid: uuid, text: text, started: time.Now().Unix()}); err != nil {
			return err
		}
		return b.emit(map[string]any{"type": "command", "uuid": uuid, "state": "started"})
	}
	return nil
}
