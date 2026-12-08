package sysres

import (
	"os"
	"os/exec"
	"runtime"
	"strings"
	"sync"

	"github.com/handline/handline/go/data/db"
	"github.com/handline/handline/go/kit/joined"
)

var machineName = sync.OnceValue(func() string {
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("scutil", "--get", "ComputerName").Output(); err == nil {
			if n := strings.TrimSpace(string(out)); n != "" {
				return n
			}
		}
	}
	h, _ := os.Hostname()
	return strings.SplitN(h, ".", 2)[0]
})

// MachineName is this machine's name as its owner set it (the computer name on macOS), else its host name; read once.
func MachineName() string { return machineName() }

// OwnName is the one name of home's machine, its device's (db.NodeName), MachineName when its node has no row yet or the read fails: what
// a text a person or agent reads calls the machine, as its reader may sit at another one.
func OwnName(q db.Q, home string) string {
	if name, err := db.NodeName(q, joined.NodeIDOf(home), MachineName()); err == nil && name != "" {
		return name
	}
	return MachineName()
}
