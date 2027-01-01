package db

import "strings"

const cliRestartMeta = "cli_restart_owed:"

// OweCLIRestart keeps that the session in terminal runs a CLI an update has since replaced: agent is started again once it is at rest.
func OweCLIRestart(q Q, agent, terminal string) error {
	return SetMeta(q, cliRestartMeta+agent, terminal)
}

// ClearCLIRestart drops the restart agent owes after an update.
func ClearCLIRestart(q Q, agent string) error { return ClearMeta(q, cliRestartMeta+agent) }

// CLIRestartsOwed is the agents that owe a restart after an update, each with the terminal of the session that owes it.
func CLIRestartsOwed(q Q) (map[string]string, error) {
	names, err := MetaNames(q, cliRestartMeta)
	if err != nil {
		return nil, err
	}
	values, err := Metas(q, names)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(values))
	for name, terminal := range values {
		out[strings.TrimPrefix(name, cliRestartMeta)] = terminal
	}
	return out, nil
}
