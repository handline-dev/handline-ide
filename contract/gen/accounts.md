<!-- Generated from contract/spec/ by contract/generate.py; do not edit. -->
# accounts methods (protocol 1)

A method marked write takes a required `request_id`. Framing, roles, errors and gates are in [protocol.md](../protocol.md); field types in `protocol.ts`.

| Method | Role | Write | Params | Result | Errors | Gates | App |
|---|---|---|---|---|---|---|---|
| `accounts.list` | agent |  | `roster?`, `usage?` | `{accounts} & ReadCursor` | `bad_request` |  | `accounts`, fed by accounts |
| `account.read_usage` | owner | yes | `account`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | state | decided: read usage |
| `account.add` | member | yes | `account?`, `vendor?`, `request_id` | `Accepted & {account, placement_ask}` | `refused`, `bad_request` | role, state | decided: add account |
| `account.login` | member | yes | `account`, `machine?`, `request_id` | `Accepted & {action, login_id, state, url, browser_opened, device_code}` | `refused`, `not_found` | role, state | decided: log in |
| `account.login_cancel` | member | yes | `login_id`, `request_id` | `Accepted & {account_removed}` | `refused`, `not_found` | role, settled | decided: cancel login |
| `account.login_code` | member | yes | `login_id`, `code`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | role, state, settled | decided: send code |
| `accounts.discover` | owner |  | none | `{found}` | `refused` |  | not cached |
| `account.adopt` | owner | yes | `vendor`, `source`, `account?`, `request_id` | `Accepted & {account}` | `refused`, `not_found`, `bad_request` | role, state | decided: use this login |
| `setup.scan` | owner |  | none | `{kinds, recent_asks}` | `refused` |  | not cached |
| `setup.bring` | owner | yes | `items`, `request_id` | `Accepted & {brought, keys}` | `refused`, `bad_request` | role | decided: bring your setup |
| `account.remove` | member | yes | `account`, `dry_run?`, `confirm?`, `request_id` | `Accepted & {would_remove, plan}` | `refused`, `not_found`, `bad_request` | role, state, settled | decided: remove |
| `account.logout` | member | yes | `account`, `machine?`, `request_id` | `Accepted` | `refused`, `not_found`, `bad_request` | role, state | decided: log out |
| `stats.get` | member |  | `window` | `Stats` | `bad_request` |  | `stats`, snapshot |
| `spend.week` | agent (only agent, member, owner) |  | none | `SpendWeek` |  |  | `spend_week`, snapshot |
| `report.day` | agent (only agent, member, owner) |  | `day?` | `DayReport` | `bad_request` |  | `report_day`, snapshot |
| `report.numbers` | agent (only agent, member, owner) |  | `days` | `ReportNumbers` | `bad_request` |  | `report_numbers`, snapshot |
| `stats.outlook` | member |  | `range` | `Outlook` | `bad_request` |  | `outlook`, snapshot |

### `accounts.list`

Accounts with login state, use, agents, recent moves.

### `account.read_usage`

Read the account's usage again now: Accepted at once, and the usage poll reads the account first at its next tick, past its cadence. accounts.list shows the reading once it lands. Asking again before that read ends is the same ask. A failed read is backed off as a polled one is, and spends no real turn while backed off. Refused (gate state) when the account is not logged in or STALLED, or its vendor has no limits to read.

### `account.add`

Register an account on this machine; it is not logged in until account.login runs. As `hl account add <name> --no-login`: the account's directory is made and linked to the shared files, and nothing is logged in, so accounts.list shows it with login_state needs_login and the accounts topic sends account.changed. A name already used is refused (gate `state`). A name that is empty, holds a slash, starts with a dot or would not be read back as text is bad_request, field `account`; a vendor the daemon has no driver for is bad_request, field `vendor`. Nothing is changed on a refusal. The account is kept for the person who adds it (accounts `owner`), on every machine it is logged in on, so only their agents use it; one added with no person calling (hl, the local app) is the install owner's. The app then calls account.login; cancelling that first login removes the account again (account.login_cancel). Offering to trust the agents' worktrees on the new account is not part of it (settings.trust).

### `account.login`

Start a login on the account; answers the login id, the URL to open and, for codex, the code to type there. No terminal is opened: the CLI runs without one, its URL is read from its stdout and its code is fed to its stdin by account.login_code. Refused with gate `state` while the account is already logging in; not_found for an unknown account. The end of a login is not a method: the accounts topic reports it in the account's `login`, state waiting, then code_sent after account.login_code, then done, or failed with a `reason`, or cancelled by account.login_cancel. A login that is done leaves login_state ok. A codex login (codex login --device-auth) goes from waiting straight to done or failed when the CLI exits, with no code_sent: account.login_code on it is refused, gate `state`. With `machine`, refused (gate `state`) with a plain reason when that machine is offline or runs a Handline too old for it; once the login ends there the machine sends a heartbeat at once, so accounts.list `machines` shows it without waiting. The login there stays the account's, kept for whom it was kept for, whoever's machine it is; for an account not kept for that machine's person it is also refused (gate `state`) when the machine runs another Handline version than this daemon, or has an account folder of its own by that name. A member may log in only an account kept for them, on this machine, a machine of their own or the machine of any workspace: anything else is refused, gate `role`.

### `account.login_cancel`

Stop a login in progress. Idempotent: a login already ended answers accepted. An id the daemon does not keep (never issued, or lost in a restart) has ended too, which is what a cancel asks: it is refused, gate settled (ended, same true). The login's whole process group is killed, since the CLI ignores SIGTERM for a second. A member may cancel only a login of an account kept for them (gate `role`). An account account.add made that was never logged in since, and is logged in on no machine, is removed with its cancelled login, as account.remove does, so a cancelled Add leaves no account behind; the reply names it in account_removed. Only the daemon's memory knows an account was never logged in, so after a restart nothing is removed.

### `account.login_code`

Hand the one-time code from the authorize page to a login waiting for it. The code is never echoed back, never in an event, a log or the request record. Refused with gate `state` when the login is not waiting for a code. A login that ended, or an id the daemon does not keep, is refused, gate settled (ended, same false): the code was not handed on. A codex login never waits for a code, so it is always refused there. A login on another machine gets the code there, passed on and kept nowhere on the way. A member may send a code only to a login of an account kept for them (gate `role`).

### `accounts.discover`

The agent CLIs on this Mac (Claude Code, Codex) and the login outside Handline each has, that an account could use. Read from each vendor's own login check only (claude auth status, codex login status, under that folder): never a credential's content. Owner only.

### `account.adopt`

Make a codex account that uses a codex login already on this Mac (accounts.discover). The account gets its own config folder with only auth.json linked to the source's, so its hooks, instructions and sessions stay out of the person's own folder; it starts logged in as the same login (login_state ok) and the accounts topic sends account.changed. While the link holds, a logout in either logs both out, which a client says before the call; a token refresh that rewrites the file can make the two drift apart, and the account then logs in on its own. Refused, gate `state`, when the source is not logged in or the name is in use; a bad name is bad_request, field account. Nothing is changed on a refusal.

### `setup.scan`

What the person's own Claude Code and Codex folders hold that Handline's shared folder does not have yet, by kind: the Bring your setup card. Reads ~/.claude, ~/.codex and, of ~/.claude.json, only mcpServers (no account value): nothing there is written. A secret is never in the result: a needs_key item names its variables, not their values. Refused when Handline's shared settings.json or mcp.json is there but not a JSON object. Owner only.

### `setup.bring`

Copy the picked items of setup.scan into Handline's shared folder, which every account of that tool links. Files and folders are copied, never linked or moved: instructions to shared/.claude/CLAUDE.md and shared/.codex/AGENTS.md; skills, commands (Codex prompts too) and subagents to shared/.claude/skills, commands and agents, which Codex accounts link as their skills and prompts. Plugins, rules and hooks are added to shared/.claude/settings.json, MCP servers to shared/mcp.json (a codex server in Claude Code's shape), each with every key replaced by its ${VAR} reference. Nothing under ~/.claude or ~/.codex is written. Something Handline already has is never replaced. Refused when the shared settings.json or mcp.json is not a JSON object, with nothing changed; one item that cannot be copied stops the rest, keeping those brought before it.

### `account.remove`

Log an account out and take it off the roster; dry_run names what would happen. An account already gone is refused, gate settled (removed, the end asked for). The sequence of `hl account remove`: refused (gate `state`) while an agent is on the account or when claude's logout fails. The account's directory is moved aside, never deleted. A machine the app logged it in on logs it out too, after the reply; one that is offline does once it is back. A dry run writes nothing and records nothing. An owner removes any account; a member only one kept for them (gate `role`).

### `account.logout`

Log an account out of one machine; the account and its logins on the other machines stay. Runs the vendor's own logout for the account on that machine only. Once done, accounts.list `machines` leaves that machine out: this daemon's own at once (its login_state is needs_login), a runner by the heartbeat it sends at once. Refused (gate `state`) while an agent of the account has a session open on that machine, when the account is not logged in there, when that machine is offline or holds the login as its own (a folder no login from this daemon made), and when the logout fails. An owner logs out any account; a member only one kept for them (gate `role`).

### `stats.get`

Counts over a window, and each agent's use of each account's weekly limit.

### `spend.week`

This week's list-price spend for the Agent defaults screen: the total since Monday, its share by model, and per agent its spend, finished tasks and median cost per task.

### `report.day`

A day's report: tasks finished, spend and the costliest task.

### `report.numbers`

The person's numbers for each of the last days: how long work waited on them and how their visits went, decisions asked of them, the median cost of a finished task, and the machines that ran agent work.

### `stats.outlook`

The week left for each vendor, recorded and guessed, each account's runway, and what the agents cost per day.

