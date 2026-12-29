package runner

import (
	"os"
	"path/filepath"
	"time"

	"github.com/handline/handline/go/data/storecopyrows"
	"github.com/handline/handline/go/internal/boardcopy"
	"github.com/handline/handline/go/protocol/rpc"
)

// OfflineChat answers person's read of their chat with agent from the copy of their own store that this machine keeps, for when the
// main computer cannot be reached. It answers only for the person whose copy this is: another person, or a machine that keeps no copy of
// that person's store (a person's key is the only one it ever opens), is told the store is offline, and a copy of another person's store
// is never opened for them, a shared machine's included. The copy is restored to a scratch file in its person's folder and read
// there; nothing is written to the copy. The answer carries when the copy last held all the main computer sent it (matched_at, and
// behind_s seconds ago) beside the person's messages with the agent and the agent's newest transcript rows.
func (r *Runner) OfflineChat(person, agent string) (map[string]any, error) {
	if !safePerson(person) {
		return nil, rpc.Refused("store offline", "store", "")
	}
	dir := boardcopy.StoreDir(r.cfg.Home, person)
	at, held := boardcopy.MatchedAt(r.cfg.Home, person)
	if files, err := boardcopy.List(dir); err != nil || len(files) == 0 || !held {
		return nil, rpc.Refused("store offline", "store", "")
	}
	folder, err := os.MkdirTemp(filepath.Join(r.cfg.Home, "people", person), "store-read-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(folder)
	scratch := filepath.Join(folder, "store.sqlite")
	if err := boardcopy.Restore(dir, scratch); err != nil { // a pull may be writing the copy: once more
		os.Remove(scratch)
		if err := boardcopy.Restore(dir, scratch); err != nil {
			r.cfg.Log("runner: the copy of the store of %s does not restore for a read: %v", person, err)
			return nil, rpc.Refused("store offline", "store", "")
		}
	}
	chat, err := storecopyrows.Read(scratch, person, agent)
	if err != nil {
		return nil, err
	}
	says, rows := []map[string]any{}, []map[string]any{}
	for _, m := range chat.Says {
		says = append(says, map[string]any{"id": m.ID, "ts": m.TS, "from": m.From, "to": m.To, "body": m.Body, "state": m.State})
	}
	for _, row := range chat.Transcript {
		rows = append(rows, map[string]any{"id": row.ID, "seq": row.Seq, "at": row.At, "kind": row.Kind, "body": row.Body})
	}
	return map[string]any{
		"matched_at": at.UTC().Format("2006-01-02T15:04:05Z"), "behind_s": int64(time.Since(at).Seconds()),
		"says": says, "transcript": rows,
	}, nil
}
