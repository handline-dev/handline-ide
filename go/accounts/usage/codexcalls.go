package usage

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"os"
)

// ParseCodexCall is the call a codex rollout line carries: its token_usage_record, one per response and keyed by the response's id
// (codex 0.174 writes one after each response; the token_count events beside it repeat the same usage, so they are not read, and an
// older codex, which writes no record, is not counted). Codex counts cached input inside input_tokens and reasoning inside output_tokens,
// as Claude counts thinking inside out (a record's total is input plus output); cache-written input is taken to be inside it as cached
// input is, though every record seen so far wrote none. The record names no folder: cwd is the session's (rolloutCwd).
func ParseCodexCall(line []byte, cwd string) (Call, bool) {
	if !bytes.Contains(line, []byte(`"token_usage_record"`)) {
		return Call{}, false
	}
	var rec struct {
		Timestamp string `json:"timestamp"`
		Type      string `json:"type"`
		Payload   struct {
			SessionID  string `json:"session_id"`
			ResponseID string `json:"response_id"`
			Model      string `json:"model"`
			Usage      *struct {
				Input      int64 `json:"input_tokens"`
				Cached     int64 `json:"cached_input_tokens"`
				CacheWrite int64 `json:"cache_write_input_tokens"`
				Output     int64 `json:"output_tokens"`
				Reasoning  int64 `json:"reasoning_output_tokens"`
			} `json:"usage"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &rec) != nil || rec.Type != "token_usage_record" {
		return Call{}, false
	}
	p, u := rec.Payload, rec.Payload.Usage
	ts, ok := callTS(rec.Timestamp)
	if !ok || u == nil || p.SessionID == "" || p.ResponseID == "" || p.Model == "" {
		return Call{}, false
	}
	return Call{Session: p.SessionID, Req: p.ResponseID, TS: ts, Model: p.Model, Cwd: cwd, Tokens: Tokens{
		Inp: max(u.Input-u.Cached-u.CacheWrite, 0), CC: u.CacheWrite, CR: u.Cached, Out: u.Output, Thinking: u.Reasoning}}, true
}

// codexCalls are the calls whole lines of the codex rollout at path carry.
func codexCalls(path string, lines []byte) []Call {
	var calls []Call
	cwd := ""
	for _, line := range bytes.Split(lines, []byte("\n")) {
		if !bytes.Contains(line, []byte(`"token_usage_record"`)) {
			continue
		}
		if cwd == "" {
			cwd = rolloutCwd(path)
		}
		if c, ok := ParseCodexCall(line, cwd); ok {
			calls = append(calls, c)
		}
	}
	return calls
}

// rolloutCwd is the folder a codex rollout's session started in, from its first line's session_meta; "" when it cannot be read.
func rolloutCwd(path string) string {
	_, cwd := rolloutSession(path)
	return cwd
}

func rolloutSession(path string) (id, cwd string) {
	f, err := os.Open(path)
	if err != nil {
		return "", ""
	}
	defer f.Close()
	line, err := bufio.NewReader(io.LimitReader(f, MaxRecordBytes)).ReadBytes('\n')
	if err != nil {
		return "", ""
	}
	var meta struct {
		Type    string `json:"type"`
		Payload struct {
			ID  string `json:"id"`
			Cwd string `json:"cwd"`
		} `json:"payload"`
	}
	if json.Unmarshal(line, &meta) != nil || meta.Type != "session_meta" {
		return "", ""
	}
	return meta.Payload.ID, meta.Payload.Cwd
}
