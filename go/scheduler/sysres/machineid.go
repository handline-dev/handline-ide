package sysres

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"os/exec"
	"regexp"
	"runtime"
	"strings"
	"sync"
)

// MachineIDEnv names, for a run of several homes on one host (a dev cluster), the machine id each home's join gives instead.
const MachineIDEnv = "HANDLINE_MACHINE_ID"

var platformUUID = regexp.MustCompile(`"IOPlatformUUID" = "([^"]+)"`)

var machineID = sync.OnceValue(func() string {
	var raw string
	if runtime.GOOS == "darwin" {
		if out, err := exec.Command("ioreg", "-rd1", "-c", "IOPlatformExpertDevice").Output(); err == nil {
			if m := platformUUID.FindSubmatch(out); m != nil {
				raw = string(m[1])
			}
		}
	} else if b, err := os.ReadFile("/etc/machine-id"); err == nil {
		raw = strings.TrimSpace(string(b))
	}
	if raw == "" {
		return ""
	}
	sum := sha256.Sum256([]byte("handline machine " + raw))
	return hex.EncodeToString(sum[:16])
})

// MachineID is a one-way fingerprint of this machine's hardware id, the same for every home on it and across installs; "" when none
// can be read. MachineIDEnv, when set, is taken instead.
func MachineID() string {
	if v := os.Getenv(MachineIDEnv); v != "" {
		return v
	}
	return machineID()
}
