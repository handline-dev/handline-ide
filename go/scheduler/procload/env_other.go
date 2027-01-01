//go:build !darwin && !linux

package procload

import "context"

// envOf cannot read another process's environment here: every process falls back to the pane's tree.
func envOf(pid int) (ProcEnv, bool) { return ProcEnv{}, false }

func readExecutables(_ context.Context, rows []Raw) {}

func processEnvValue(int, string) (string, bool) { return "", false }
