<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# accounts methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `accounts.list` | agent |  | `roster?`, `usage?` | `{accounts} & ReadCursor` | `bad_request` |  | `accounts`, fed by accounts |
| `account.wake` | owner | yes | `account`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | state | decided: wake |
| `account.read_usage` | owner | yes | `account`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | state | decided: read usage |
| `account.add` | member | yes | `account?`, `vendor?`, `request_id` | `Accepted & {account}` | `refused`, `bad_request` | role, state | decided: add account |
| `account.login` | member | yes | `account`, `machine?`, `request_id` | `Accepted & {login_id, state, url, device_code}` | `refused`, `not_found` | role, state | decided: log in |
| `account.login_cancel` | member | yes | `login_id`, `request_id` | `Accepted` | `refused`, `not_found` | role | decided: cancel login |
| `account.login_code` | member | yes | `login_id`, `code`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | role, state | decided: send code |
| `accounts.discover` | owner |  | none | `{found}` | `refused` |  | not cached |
| `account.adopt` | owner | yes | `vendor`, `source`, `account?`, `request_id` | `Accepted & {account}` | `refused`, `not_found`, `bad_request` | role, state | decided: use this login |
| `account.remove` | owner | yes | `account`, `dry_run?`, `confirm?`, `request_id` | `Accepted & {would_remove, plan}` | `refused`, `not_found`, `bad_request` |  | decided: remove |
| `stats.get` | member |  | `window` | `Stats` | `bad_request` |  | `stats`, snapshot |
| `spend.week` | agent (only agent, owner) |  | none | `SpendWeek` |  |  | `spend_week`, snapshot |
| `report.day` | agent (only agent, owner) |  | `day?` | `DayReport` | `bad_request` |  | `report_day`, snapshot |
| `report.numbers` | agent (only agent, owner) |  | `days` | `ReportNumbers` | `bad_request` |  | `report_numbers`, snapshot |
| `stats.outlook` | member |  | `range`, `agent?` | `Outlook` | `bad_request` |  | `outlook`, snapshot |
| `stats.retro` | member |  | `task` | `Retro` | `not_found`, `bad_request` |  | `retro`, snapshot |

### `accounts.list`

Accounts with login state, use, agents, recent moves.

### `account.wake`

Wake a STALLED account: its stall ends, agents may be placed on it again and the agents stalled with it are released, as session.wake clears a stalled agent (hl account wake). A login on the account, or a turn that ends well there, ends the stall too. Refused (gate state) when the account is not stalled.

### `account.read_usage`

Read the account's usage again now: Accepted at once, and the usage poll reads the account first at its next tick, past its cadence. accounts.list shows the reading once it lands. Asking again before that read ends is the same ask. A failed read is backed off as a polled one is, and spends no real turn while backed off. An account logged in on a runner only is read there, with that runner's next heartbeat. Refused (gate state) when the account is logged in neither here nor on a machine online now, or STALLED, or its vendor has no limits to read.

### `account.add`

Register an account on this machine; it is not logged in until account.login runs. As `hl account add <name> --no-login`: the account's directory is made and linked to the shared files, and nothing is logged in, so accounts.list shows it with login_state needs_login and the accounts topic sends account.changed. A name already used is refused (gate `state`). A name that is empty, holds a slash, starts with a dot or would not be read back as text is bad_request, field `account`; a vendor the daemon has no driver for is bad_request, field `vendor`. Nothing is changed on a refusal. The account is kept for the person who adds it (accounts `owner`), on every machine it is logged in on, so only their agents use it; one added with no person calling (hl, the local app) is the install owner's. The app then calls account.login. Offering to trust the agents' worktrees on the new account is not part of it (settings.trust).

### `account.login`

Start a login on the account; answers the login id, the URL to open and, for codex, the code to type there. No terminal is opened: the CLI runs without one, its URL is read from its stdout and its code is fed to its stdin by account.login_code. Refused with gate `state` while the account is already logging in; not_found for an unknown account. The end of a login is not a method: the accounts topic reports it in the account's `login`, state waiting, then code_sent after account.login_code, then done, or failed with a `reason`, or cancelled by account.login_cancel. A login that is done leaves login_state ok. A codex login (codex login --device-auth) goes from waiting straight to done or failed when the CLI exits, with no code_sent: account.login_code on it is refused, gate `state`. With `machine`, refused (gate `state`) with a plain reason when that machine is offline or runs a Handline too old for it; once the login ends there the machine sends a heartbeat at once, so accounts.list `machines` shows it without waiting. The login there stays the account's, kept for whom it was kept for, whoever's machine it is; for an account not kept for that machine's person it is also refused (gate `state`) when the machine runs another Handline version than this daemon, or has an account folder of its own by that name. A member may log in only an account kept for them, on this machine, a machine of their own or the machine of any workspace: anything else is refused, gate `role`.

### `account.login_cancel`

Stop a login in progress. Idempotent: a login already ended answers accepted. An id the daemon never issued is not_found. The login's whole process group is killed, since the CLI ignores SIGTERM for a second. A member may cancel only a login of an account kept for them (gate `role`).

### `account.login_code`

Hand the one-time code from the authorize page to a login waiting for it. The code is never echoed back, never in an event, a log or the request record. Refused with gate `state` when the login is not waiting for a code. An id the daemon never issued is not_found. A codex login never waits for a code, so it is always refused there. A login on another machine gets the code there, passed on and kept nowhere on the way. A member may send a code only to a login of an account kept for them (gate `role`).

### `accounts.discover`

Logins already on this Mac, outside Handline, that an account could use: ~/.claude and ~/.codex. Read from each vendor's own login check only (claude auth status, codex login status, under that folder): never a credential's content. Owner only.

### `account.adopt`

Make a codex account that uses a codex login already on this Mac (accounts.discover). The account gets its own config folder with only auth.json linked to the source's, so its hooks, instructions and sessions stay out of the person's own folder; it starts logged in as the same login (login_state ok) and the accounts topic sends account.changed. While the link holds, a logout in either logs both out, which a client says before the call; a token refresh that rewrites the file can make the two drift apart, and the account then logs in on its own. Refused, gate `state`, when the source is not logged in or the name is in use; a bad name is bad_request, field account. Nothing is changed on a refusal.

### `account.remove`

Log an account out and take it off the roster; dry_run names what would happen. The sequence of `hl account remove`: refused (gate `state`) while an agent is on the account or when claude's logout fails. The account's directory is moved aside, never deleted. A machine the app logged it in on logs it out too, after the reply; one that is offline does once it is back. A dry run writes nothing and records nothing.

### `stats.get`

Counts over a window, and each agent's use of each account's weekly limit.

### `spend.week`

This week's list-price spend for the Agent defaults screen: the total since Monday, its share by model, and per agent its spend, finished tasks and median cost per task.

### `report.day`

A day's report: tasks finished, spend and the costliest task.

### `report.numbers`

The person's three numbers for each of the last days: decisions asked of them, the median cost of a finished task, and the machines that ran agent work.

### `stats.outlook`

The week left of the accounts together, recorded and guessed, each account's runway, and what the agents cost per day.

### `stats.retro`

What a founder's task cost: wall time, and tokens per agent from the doing windows of its subtree. A read only. The subtree is the task and every task opened under it, to any depth. A doing window of a task runs from the moment its holder began it (task_begin or task_start, or a delivery of it landing with the holder) to the first of: done, discard, release, a report, any other move out of doing, handoff to another agent, or the holder beginning another task. A holder has at most one open window, so its windows never overlap; doing_seconds is time the agent held the task in doing, waits on a blocker included. A call of token_calls counts to an agent when its ts is after a window's begin and up to its end (as in stats.get) in one of that agent's windows and its cwd is in that agent's worktree. Calls outside every window are not counted. A task that is not found is `not_found`; a task that is not a founder's task (its reporter is not human) is `bad_request`.

