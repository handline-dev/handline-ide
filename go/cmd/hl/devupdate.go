package main

import (
	"fmt"
	"os"

	"github.com/handline/handline/go/internal/hlclient"
)

// updateDevice is `hl device update <device>`: one machine of the cluster, by its id or name (the daemon reads which).
func updateDevice(c *hlclient.Client, target string) int {
	if ok, said, _ := c.Written("device.update", map[string]any{"device": target}); !ok {
		fmt.Fprintln(os.Stderr, said)
		return 1
	}
	fmt.Printf("updating: %s\n", target)
	return 0
}

// renameDevice is `hl device rename <device> <name>`: the device by its id or name gets name, the cluster owner's call.
func renameDevice(c *hlclient.Client, target, name string) int {
	if ok, said, _ := c.Written("device.rename", map[string]any{"device": target, "name": name}); !ok {
		fmt.Fprintln(os.Stderr, said)
		return 1
	}
	fmt.Printf("renamed: %s is %s\n", line(target), line(name))
	return 0
}
