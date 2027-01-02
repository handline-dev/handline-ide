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

An agent's session uses the stored row word and its terminal and closed mark. A queued row is Starting even when its terminal has been
opened: the session is only proven when it is seen. A stop record adds Retrying to the row; a machine going away is an event, not a
stored state. The transition rules in `sessionstate` also cover the less common events and their refusals.

```mermaid
stateDiagram-v2
  [*] --> Closed: registered
  Closed --> Starting: work or retry
  Starting --> OpenIdle: session seen
  Starting --> Retrying: start failed
  Retrying --> Starting: retry due
  Retrying --> OpenIdle: session seen
  Retrying --> Stopped: repeated failure
  Starting --> Stopped: stop needs a person
  OpenIdle --> Working: prompt taken
  Working --> OpenIdle: turn ended
  OpenIdle --> Closing: handoff begins
  Working --> Closing: handoff begins
  Closing --> ClosingRetry: handoff times out
  Closing --> OpenIdle: handoff ends without a move
  Closing --> Parked: handoff recorded
  Parked --> Starting: wake due with work
  Stopped --> Starting: retry
  Stopped --> OpenIdle: stop lifted
  OpenIdle --> Closed: machine gone
  Working --> Closed: machine gone
```

Closed and OpenIdle use `IDLE`, distinguished by the session fact. Starting uses `QUEUED`, Working `RUNNING`, Closing `HANDOFF`,
ClosingRetry `DEGRADED`, Parked `PARKED`, and Stopped `STALLED`. An ended session can retain Closing, ClosingRetry, Parked or Stopped;
the session end sequence decides what follows.

A message's way to its agent's session is kept on its request (`db/sending.go`, the only writer): `sending` is the state while the
request is queued, and its end is the request's own state. The step table there holds every event in every state and its refusals.

```mermaid
stateDiagram-v2
  [*] --> Waiting: message or task queued
  Waiting --> Sent: written
  Sent --> Held: kept behind a running turn
  Held --> Sent: turn ended, or sent now
  Held --> Waiting: session ended, or daemon restarted
  Sent --> Waiting: nothing was written
  Sent --> Arrived: session shows it
  Sent --> Unsure: session ended first, or time ran out
  Unsure --> Arrived: its record shows it
  Unsure --> Waiting: its record does not show it, or cannot be read
  Waiting --> Withdrawn: taken back
  Held --> Withdrawn: taken back
  Sent --> Withdrawn: its task ended or was given to another
  Unsure --> Withdrawn: its task ended or was given to another
```

A write is recorded before it starts, so a restart finds it: Held waits again, Sent and Unsure are looked for in the session's record.
A message written again has a new operation (`request:7`, then `request:7#2`). `send_note` says why it is written again or heads it:
`again` was not in a live session's record once, and a second miss in that session leaves it Unsure until it is seen or the session ends;
`maybe` had no record to look in, and its next write says the agent may have it already; `stays` is Unsure and not written by itself (a
`!` command stays so for good); `restarting` came while its agent restarted.

Test it alone: `cd go/data && GOWORK=off go test ./...`, which `tools/test-go.sh ./data/...` runs too.
