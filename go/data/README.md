# data

The daemon's records and the team's files: its own Go module, `github.com/handline/handline/go/data`. It imports `go/kit`,
`go/protocol` and `go/agentctl` only; the daemon at `go/` requires it with a `replace` to this folder, and `go/go.work` lists it.

| Package | What it is |
|---|---|
| `db` | The statements on the daemon's tables |
| `sessionstate` | The one writer of an agent's session state: every other package tells it what happened |
| `states`, `rowstate` | The states an agent is in, what wakes each, and the words agent_state.state holds |
| `stream` | The event stream clients subscribe to |
| `team` | The agents' and accounts' files, routing, standing consent |
| `agenthost` | What the daemon tells agentctl about a Handline home |
| `homeinit` | Sets a Handline home up: its folders, shared settings and hooks, Handline's own skills, an agent's sandbox and permission entries |

Test it alone: `cd go/data && GOWORK=off go test ./...`, which `tools/test-go.sh ./data/...` runs too.
