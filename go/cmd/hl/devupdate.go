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
