package main

import (
	"fmt"
	"os"

	"github.com/handline/handline/go/internal/hlclient"
)

// updateDevice is `hl device update <device|all>`: one machine of the cluster, by its id or name (the daemon reads which), or every one
// with an update.
func updateDevice(c *hlclient.Client, target string) int {
	if target == "all" {
		ok, said, got := c.Written("devices.update_all", nil)
		if !ok {
			fmt.Fprintln(os.Stderr, said)
			return 1
		}
		updated, _ := got["updated"].([]any)
		refused, _ := got["refused"].([]any)
		for _, x := range updated {
			r, _ := x.(map[string]any)
			fmt.Printf("updating: %s\n", line(r["name"]))
		}
		for _, x := range refused {
			r, _ := x.(map[string]any)
			fmt.Printf("refused: %s: %s\n", line(r["name"]), line(r["reason"]))
		}
		if len(updated)+len(refused) == 0 {
			fmt.Println("every machine runs the newest version it can take")
		}
		if len(refused) > 0 {
			return 1
		}
		return 0
	}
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
