package runner

import (
	"encoding/json"

	"github.com/handline/handline/go/kit/atomicfile"
)

// MainSession is a still-open local session the former main computer carries into runner mode.
type MainSession struct {
	Agent, Handle, Folder, AgentDir, Memory string
	Pid                                     int
	MemoryUnknown                           bool
}

// KeepMainSessions replaces any old runner state with the sessions the former main computer still has.
func KeepMainSessions(home string, sessions []MainSession) error {
	kept := make(map[string]session, len(sessions))
	for _, item := range sessions {
		s := session{Handle: item.Handle, Pid: item.Pid, Folder: item.Folder, Agent: item.AgentDir, Memory: item.Memory, MemoryUnknown: item.MemoryUnknown}
		kept[item.Agent] = s
	}
	data, err := json.Marshal(kept)
	if err != nil {
		return err
	}
	return atomicfile.Write(StateFile(home), string(data))
}
