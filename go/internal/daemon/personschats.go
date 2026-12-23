package daemon

import (
	"encoding/json"
	"errors"
	"os"
	"strconv"
	"time"

	"github.com/handline/handline/go/internal/chatcontinue"
	"github.com/handline/handline/go/internal/chats"
	"github.com/handline/handline/go/kit/joined"
)

// personsChats is where this machine keeps the person's own Claude Code and Codex chats, never an agent's account folder.
func (d *Daemon) personsChats() chats.Roots {
	home, _ := os.UserHomeDir()
	return chats.RootsOf(home, d.cfg.Home, os.Getenv)
}

// chatsEnv is what the chat reads run on: this machine's chats, and the other machines of the cluster that hold some.
func (d *Daemon) chatsEnv() chats.Env {
	env := chats.Env{Roots: d.personsChats, Self: joined.NodeIDOf(d.cfg.Home), Now: time.Now}
	if d.nodes != nil {
		env.Machine = d.nodes.Project
	}
	return env
}

// readChat is a page of a chat as chats.read answers it, for the takeover of a chat.
func (d *Daemon) readChat(machine, id string, page int) (chatcontinue.Page, error) {
	got, err := d.chatsEnv().Handler("chats.read")(nil, map[string]any{"machine": machine, "id": id, "page": json.Number(strconv.Itoa(page))})
	if err != nil {
		return chatcontinue.Page{}, err
	}
	m, ok := got.(map[string]any)
	if !ok {
		return chatcontinue.Page{}, errors.New("chats.read answered in a form this daemon does not read")
	}
	str := func(k string) string { v, _ := m[k].(string); return v }
	pages := 0
	switch n := m["pages"].(type) { // an int from this machine, a number read from JSON from another
	case int:
		pages = n
	case float64:
		pages = int(n)
	case json.Number:
		v, _ := n.Int64()
		pages = int(v)
	}
	return chatcontinue.Page{ID: str("id"), Tool: str("tool"), Folder: str("folder"), Title: str("title"), Text: str("text"), Pages: pages}, nil
}
