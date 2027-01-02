// Generated from contract/spec/ by contract/generate.py; do not edit.
import type { Topic } from '@handline/client';

/** The cache entry of each read (x-app-cache): its name in the key, the param that names the entry, the topic that keeps it fresh. */
export const reads = {
  "daemon.status": { resource: "status", feed: "status" },
  "lease.get": { resource: "leases" },
  "run.list": { resource: "runs" },
  "running.list": { resource: "running" },
  "load.get": { resource: "load" },
  "search": { resource: "search" },
  "operation.get": { resource: "operation", id: "operation", feed: "operations" },
  "prefs.get": { resource: "prefs", feed: "prefs" },
  "connection.addresses": { resource: "addresses" },
  "settings.get": { resource: "settings" },
  "settings.list": { resource: "settings_list" },
  "secrets.list": { resource: "secrets_list" },
  "screen.history": { resource: "screen-history" },
  "screen.always": { resource: "screen-always", feed: "agents" },
  "accounts.list": { resource: "accounts", feed: "accounts" },
  "stats.get": { resource: "stats" },
  "spend.week": { resource: "spend_week" },
  "report.day": { resource: "report_day" },
  "report.numbers": { resource: "report_numbers" },
  "stats.outlook": { resource: "outlook" },
  "agents.list": { resource: "agents", feed: "agents" },
  "agent.get": { resource: "agent", id: "agent", feed: "agents" },
  "agent.options": { resource: "agent-options" },
  "agent.places": { resource: "agent-places", id: "agent", feed: "agents" },
  "agent.jobs": { resource: "agent_jobs", feed: "agents" },
  "prompt.list": { resource: "prompts", id: "agent", feed: "for_you" },
  "agent.strip": { resource: "strip", id: "agent", feed: "agents" },
  "access.list": { resource: "access", id: "agent", feed: "agents" },
  "sandbox.always": { resource: "sandbox-always", id: "workspace", feed: "agents" },
  "schedules.list": { resource: "schedules" },
  "chat.transcript": { resource: "chat-transcript", id: "agent", feed: "chat" },
  "chat.page": { resource: "chat-page", id: "agent", feed: "chat" },
  "chat.locate": { resource: "chat-locate" },
  "chat.step": { resource: "chat-step", id: "item" },
  "chat.search": { resource: "chat-search" },
  "attachment.files": { resource: "attachment-files", id: "id" },
  "inbox.list": { resource: "inbox", feed: "inbox" },
  "device.asks": { resource: "device_asks", feed: "device_asks" },
  "devices.list": { resource: "devices", feed: "devices" },
  "signin.status": { resource: "signin" },
  "device.cli_update": { resource: "device.cli_update", feed: "nodes" },
  "device.share_asks": { resource: "share_asks", feed: "device_asks" },
  "node.status": { resource: "nodes", feed: "nodes" },
  "data.status": { resource: "data", feed: "nodes" },
  "office.get": { resource: "office", id: "workspace", feed: "office" },
  "office.changes": { resource: "office-changes", id: "workspace", feed: "office" },
  "repos.list": { resource: "repos" },
  "repos.recent": { resource: "recent_repos" },
  "worktrees.list": { resource: "worktrees" },
  "worktree.diff": { resource: "worktree-diff" },
  "files.list": { resource: "files" },
  "file.read": { resource: "file" },
  "tasks.list": { resource: "tasks", feed: "tasks" },
  "task.get": { resource: "task", id: "task", feed: "tasks" },
  "task.history": { resource: "task-history", id: "task" },
  "task.time": { resource: "task-time", id: "task", feed: "tasks" },
  "task.pr": { resource: "task-pr", id: "task" },
  "task.changes": { resource: "task-changes" },
  "requests.view": { resource: "requests-view", feed: "for_you" },
  "task.comment.recipients": { resource: "comment-recipients", feed: "tasks" },
  "task.board": { resource: "board", feed: "tasks" },
  "task.places": { resource: "task-places", id: "task", feed: "tasks" },
  "people.list": { resource: "people", feed: "people" },
  "github.list": { resource: "github", feed: "people" },
  "workspaces.list": { resource: "workspaces", feed: "workspaces" },
  "team.get": { resource: "team" },
  "proposal.list": { resource: "proposals", feed: "proposals" },
  "groups.changes": { resource: "group-changes", id: "workspace", feed: "workspaces" },
  "team.templates": { resource: "team-templates" },
} as const satisfies Record<string, { resource: string; id?: string; feed?: Topic }>;

/** The reads the app does not cache (x-app-cache false). */
export const NOT_CACHED = ["hello", "whoami", "subscribe", "unsubscribe", "daemon.slow", "lease.take", "lease.release", "lease.extend", "work.committed", "screen.list", "screen.shot", "screen.see", "screen.control", "screen.picture", "screen.icon", "land.handoff", "land.check", "accounts.discover", "setup.scan", "agent.log", "session.launch_prepare", "session.adopt", "permission.ask", "progress.get", "agent.context", "agent.memory", "attachment.get", "inbox.queue", "request.read", "chats.list", "chats.read", "chats.search", "device.ask_wait", "app.state", "node.unshared_preview", "node.own_tasks_preview", "node.forward", "node.turn", "node.macos_ask", "node.transcript", "node.heartbeat", "node.tokens", "node.copy.pull", "node.copy.stores", "node.work.mirror", "node.build.read", "daemon.login_path", "node.promote", "node.handover", "node.took_over", "node.handover_failed", "node.launch", "node.agent_files", "node.agent_upload", "traffic.get", "repos.chats", "desks.list", "file.get", "doc.open", "doc.pull", "doc.close", "screen.attach", "screen.detach", "screen.need", "screen.act", "screen.status", "task.file", "settled.get", "lessons.list", "workspace.rules", "team.suggest", "terminal.attach", "terminal.history", "terminal.open", "terminal.detach", "webtab.mine", "webtab.list"] as const;

/** The writes the app does not make from a screen (x-app-write false). */
export const NOT_WRITTEN = ["hook.record", "subagent.start", "say", "request.withdraw", "device.ask", "device.ask_reveal", "device.redeem", "device.redeem_failed", "device.relay", "device.push_token", "task.handoff", "task.progress", "task.begin", "task.start", "task.wait", "lesson.add", "lesson.merge", "proposal.propose", "presence.office", "person.join", "webtab.set", "webtab.drop", "webtab.serve", "webtab.view", "webtab.open", "webtab.use", "webtab.release", "webtab.close", "webtab.frame", "webtab.passkey", "webtab.held", "webtab.continue", "webtab.here"] as const;

/** What each event's data must carry (the schema's required fields); the bridge reads the topic again for one that does not. */
export const EVENT_REQUIRED: Record<string, readonly string[]> = {
  "status.changed": [
    "alive",
    "version",
    "protocol",
    "schema",
    "started_at",
    "terminal_host",
    "agents",
    "inbox"
  ],
  "account.changed": [
    "name",
    "login_state",
    "five_hour",
    "weekly",
    "agents",
    "machines",
    "moves",
    "label",
    "vendor",
    "recover",
    "cycle"
  ],
  "agent.changed": [
    "key",
    "name",
    "workspace",
    "owner",
    "role",
    "model",
    "effort",
    "state",
    "state_detail",
    "state_since",
    "account",
    "task",
    "cache_until",
    "has_dialog"
  ],
  "agent.detail": [
    "key",
    "worktree",
    "terminal",
    "session_id",
    "session_open",
    "input_holders",
    "account_pick",
    "prompt",
    "cwd",
    "macos_ask",
    "account_label"
  ],
  "agent.removed": [
    "key"
  ],
  "access.changed": [
    "agent",
    "rules"
  ],
  "inbox.added": [
    "id",
    "kind",
    "agent",
    "title",
    "body",
    "evidence",
    "task",
    "created",
    "read",
    "prompt"
  ],
  "inbox.changed": [
    "id",
    "kind",
    "agent",
    "title",
    "body",
    "evidence",
    "task",
    "created",
    "read",
    "prompt"
  ],
  "task.changed": [
    "id",
    "from",
    "to",
    "title",
    "state",
    "time_box",
    "parent",
    "created",
    "delivered",
    "done",
    "hold_reason",
    "block_reason",
    "evidence"
  ],
  "attachment.removed": [
    "id"
  ],
  "chat.working": [
    "turn_running",
    "line",
    "since"
  ],
  "operation.progress": [
    "id",
    "kind",
    "state",
    "step",
    "steps_done",
    "steps_total",
    "message",
    "result",
    "agent"
  ],
  "device.paired": [
    "id",
    "name",
    "role",
    "created",
    "last_seen",
    "connected",
    "push"
  ],
  "device.changed": [
    "id",
    "name",
    "role",
    "created",
    "last_seen",
    "connected",
    "push"
  ],
  "device.revoked": [
    "device"
  ],
  "proposal.raised": [
    "proposal"
  ],
  "proposal.settled": [
    "proposal"
  ],
  "prefs.changed": [
    "nav"
  ],
  "for_you.opened": [
    "item",
    "count"
  ],
  "for_you.closed": [
    "kind",
    "id",
    "count"
  ],
  "for_you.changed": [
    "requests"
  ],
  "for_you.notice": [
    "notice",
    "count"
  ],
  "for_you.settled": [
    "settled",
    "settled_since"
  ],
  "office.changed": [
    "workspace",
    "version",
    "change",
    "by",
    "said",
    "aside"
  ]
};
