package phone

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sort"
	"time"
)

// What the Share extension needs of the master: the chats it can send to, and one message with the files shared. The extension has no
// app running behind it, so each call has a connection of its own, as Answer has.

const (
	shareListWait = 10 * time.Second
	shareSendWait = 120 * time.Second
	// shareChunk is the size of one attachment.put, as the app sends it.
	shareChunk = 512 * 1024
	// shareMaxBytes is the daemon's limit for one file.
	shareMaxBytes = 10 * 1024 * 1024
)

type shareAgent struct {
	Key       string `json:"key"`
	Name      string `json:"name"`
	Workspace string `json:"workspace"`
	At        string `json:"at"`
}

// ShareAgents is the agents of the cluster id as JSON, newest chat first: [{"key", "name", "workspace", "at"}], the workspace as its name.
func (c *Client) ShareAgents(id string) (string, error) {
	var out []shareAgent
	err := c.session(id, shareListWait, func(call caller) error {
		var agents struct {
			Agents []struct {
				Key         string `json:"key"`
				Name        string `json:"name"`
				Workspace   string `json:"workspace"`
				HiredFrom   string `json:"hired_from"`
				StateSince  string `json:"state_since"`
				LastToOwner *struct {
					At string `json:"at"`
				} `json:"last_to_founder"`
			} `json:"agents"`
		}
		if err := call("agents.list", map[string]any{}, &agents); err != nil {
			return err
		}
		var spaces struct {
			Workspaces []struct {
				Key  string `json:"key"`
				Name string `json:"name"`
			} `json:"workspaces"`
		}
		if err := call("workspaces.list", map[string]any{}, &spaces); err != nil {
			return err
		}
		named := map[string]string{}
		for _, w := range spaces.Workspaces {
			named[w.Key] = w.Name
		}
		for _, a := range agents.Agents {
			if a.HiredFrom != "" {
				continue // a seat is its agent's
			}
			at := a.StateSince
			if a.LastToOwner != nil && a.LastToOwner.At > at {
				at = a.LastToOwner.At
			}
			out = append(out, shareAgent{Key: a.Key, Name: a.Name, Workspace: named[a.Workspace], At: at})
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At > out[j].At })
	b, err := json.Marshal(out)
	return string(b), err
}

type sharedFile struct {
	Path string `json:"path"`
	Name string `json:"name"`
	Mime string `json:"mime"`
}

// ShareSend sends the message body to the agent, a key from ShareAgents, with the files named by files, JSON [{"path", "name", "mime"}]
// of files on this phone. It returns once the daemon took the message; a failure says why in words a person reads.
func (c *Client) ShareSend(id, agent, body, files string) error {
	var list []sharedFile
	if err := json.Unmarshal([]byte(files), &list); err != nil {
		return errors.New("the shared files cannot be read")
	}
	return c.session(id, shareSendWait, func(call caller) error {
		ids := []string{}
		for _, f := range list {
			attachment, err := putFile(call, f)
			if err != nil {
				return fmt.Errorf("%s: %w", f.Name, err)
			}
			ids = append(ids, attachment)
		}
		params := map[string]any{"agent": agent, "body": body, "request_id": operationID()}
		if len(ids) > 0 {
			params["attachments"] = ids
		}
		return call("chat.send", params, nil)
	})
}

// putFile uploads one file in chunks and returns the id of its attachment.
func putFile(call caller, f sharedFile) (string, error) {
	file, err := os.Open(f.Path)
	if err != nil {
		return "", errors.New("it cannot be read")
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return "", errors.New("it cannot be read")
	}
	if info.Size() == 0 {
		return "", errors.New("the file is empty")
	}
	if info.Size() > shareMaxBytes {
		return "", errors.New("over 10 MB")
	}
	mime := f.Mime
	if mime == "" {
		mime = "application/octet-stream"
	}
	var upload string
	var offset int64
	buf := make([]byte, shareChunk)
	for {
		n, err := io.ReadFull(file, buf)
		if err != nil && err != io.ErrUnexpectedEOF && err != io.EOF {
			return "", errors.New("it cannot be read")
		}
		params := map[string]any{
			"name": f.Name, "mime": mime, "bytes": info.Size(),
			"data": base64.StdEncoding.EncodeToString(buf[:n]), "request_id": operationID(),
		}
		if offset > 0 {
			params["offset"] = offset
		}
		if upload != "" {
			params["upload"] = upload
		}
		var r struct {
			Upload     string `json:"upload"`
			Received   int64  `json:"received"`
			Attachment *struct {
				ID string `json:"id"`
			} `json:"attachment"`
		}
		if err := call("attachment.put", params, &r); err != nil {
			return "", err
		}
		if r.Attachment != nil {
			return r.Attachment.ID, nil
		}
		upload, offset = r.Upload, r.Received
		if n == 0 || offset >= info.Size() {
			return "", errors.New("the computer did not take it")
		}
	}
}

func operationID() string {
	b := make([]byte, 12)
	_, _ = rand.Read(b)
	return "share-" + hex.EncodeToString(b)
}
