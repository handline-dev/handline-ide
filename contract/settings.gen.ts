// Generated from go/internal/settingsreg (Defs) by its TestSettingsTSIsCurrent; do not edit.
/* eslint-disable */

/** One setting of the registry; default is its built-in value. */
export type SettingDef = {
  label: string;
  group: string;
  scopes: readonly ("cluster" | "workspace" | "agent" | "device" | "account")[];
  kind: "bool" | "int" | "number" | "choice" | "text" | "list";
  choices?: readonly string[];
  min?: number;
  max?: number;
  default: unknown;
  widens?: "off" | "on" | "raise" | "add" | "remove" | "any";
  surface?: true;
};

/** Every setting of the registry by key, in the order the screens list them. */
export const SETTINGS = {
  "model": { label: "Model", group: "Cost", scopes: ["cluster","agent"], kind: "text", default: "sonnet", surface: true },
  "effort": { label: "Effort", group: "Cost", scopes: ["cluster","agent"], kind: "choice", choices: ["low","medium","high","xhigh","max"], default: "medium", surface: true },
  "context_k": { label: "Context limit", group: "Cost", scopes: ["agent"], kind: "int", min: 1, default: 300 },
  "default_model_codex": { label: "Codex model", group: "Cost", scopes: ["cluster"], kind: "text", default: "" },
  "default_effort_codex": { label: "Codex effort", group: "Cost", scopes: ["cluster"], kind: "choice", choices: ["low","medium","high","xhigh","max"], default: "medium" },
  "review_flow": { label: "Founder reviews finished work", group: "Review", scopes: ["cluster"], kind: "bool", default: false, widens: "off", surface: true },
  "review_required": { label: "Review needed", group: "Review", scopes: ["cluster","workspace"], kind: "bool", default: null, widens: "off", surface: true },
  "summary_required": { label: "Summary needed", group: "Review", scopes: ["cluster","workspace"], kind: "bool", default: null, widens: "off", surface: true },
  "screen_fix_lines": { label: "Lines a screen fix may change", group: "Review", scopes: ["cluster","agent"], kind: "int", min: 0, default: 150 },
  "land_by": { label: "Land by", group: "Review", scopes: ["cluster","workspace"], kind: "text", default: null },
  "land_check": { label: "Land check", group: "Review", scopes: ["cluster","workspace"], kind: "text", default: null, widens: "any" },
  "office_arrange": { label: "Who else arranges the office", group: "Town", scopes: ["cluster","workspace"], kind: "choice", choices: ["lead","team"], default: null, widens: "any" },
  "office_hang": { label: "Team hangs things in the office", group: "Town", scopes: ["cluster","workspace"], kind: "bool", default: null, widens: "any" },
  "landed_deadline_s": { label: "Watch a pull request for", group: "Review", scopes: ["cluster"], kind: "int", min: 1, default: 604800 },
  "review.contract": { label: "Contract and data work looked at", group: "Review", scopes: ["agent"], kind: "choice", choices: ["every","one_in_two","one_in_three","one_in_five","never"], default: "every", widens: "raise" },
  "review.screen": { label: "Screen work looked at", group: "Review", scopes: ["agent"], kind: "choice", choices: ["every","one_in_two","one_in_three","one_in_five","never"], default: "every", widens: "raise" },
  "review.daemon": { label: "Daemon work looked at", group: "Review", scopes: ["agent"], kind: "choice", choices: ["every","one_in_two","one_in_three","one_in_five","never"], default: "every", widens: "raise" },
  "review.docs": { label: "Docs work looked at", group: "Review", scopes: ["agent"], kind: "choice", choices: ["every","one_in_two","one_in_three","one_in_five","never"], default: "every", widens: "raise" },
  "block_screen_capture": { label: "Block captures", group: "Screen capture", scopes: ["cluster","agent"], kind: "bool", default: false, widens: "off", surface: true },
  "screencapture_via_handline": { label: "Captures go through Handline", group: "Screen capture", scopes: ["cluster"], kind: "bool", default: false, surface: true },
  "mode": { label: "Permission mode", group: "Claude Code", scopes: ["agent"], kind: "choice", choices: ["plan","default","acceptEdits","auto"], default: "auto", widens: "raise" },
  "mode_max": { label: "Highest permission mode", group: "Claude Code", scopes: ["cluster","workspace"], kind: "choice", choices: ["plan","default","acceptEdits","auto"], default: null, widens: "raise" },
  "tools_deny": { label: "Denied tools", group: "Claude Code", scopes: ["cluster","workspace"], kind: "list", default: null, widens: "remove" },
  "browser": { label: "Browser", group: "Claude Code", scopes: ["agent"], kind: "choice", choices: ["off","chrome"], default: "off", widens: "raise" },
  "no_silence_reminder": { label: "No reminder to speak", group: "Claude Code", scopes: ["cluster","agent"], kind: "bool", default: false },
  "lean_prompt": { label: "Lean prompt", group: "Claude Code", scopes: ["cluster","agent"], kind: "bool", default: false },
  "sandbox": { label: "Sandbox", group: "Sandbox", scopes: ["agent"], kind: "bool", default: null, widens: "off" },
  "sandbox_allow": { label: "Sandbox allows", group: "Sandbox", scopes: ["agent"], kind: "text", default: "", widens: "add" },
  "compact_at_task_end": { label: "Compact at task end", group: "Compaction", scopes: ["cluster","agent"], kind: "bool", default: false, surface: true },
  "compact_now_stops_turn": { label: "Compact now stops the turn", group: "Compaction", scopes: ["cluster","agent"], kind: "bool", default: false },
  "fresh_after_task": { label: "Fresh session after a task", group: "Compaction", scopes: ["cluster","agent"], kind: "bool", default: false },
  "context_clear_past_background": { label: "Clear past background work", group: "Compaction", scopes: ["cluster"], kind: "bool", default: false },
  "handoff_note": { label: "Handoff note", group: "Compaction", scopes: ["cluster","agent"], kind: "bool", default: true },
  "handoff_prompt": { label: "Handoff prompt", group: "Compaction", scopes: ["cluster","agent"], kind: "text", default: "Write your handoff to {path} now, while your prompt cache is warm, with one Write (replace what is there), then stop and run nothing else. The next session of you, if it starts fresh, reads it first: copy yourself into it. At most {max} characters, about 30 lines, only what `hl` and your memory cannot tell it: (1) the founder's words typed to you in the terminal this session that are on no task or message: verbatim, each with its time; (2) the exact state of the work in hand: the files you changed and what is half done in them, what is not committed, and the branch; (3) what you were deciding and why; (4) the next step, only when it follows from the most recent request; otherwise write 'next: none'. Do not invent work; (5) promises or doubts not yet on any task; (6) who you wait on, as T\u003cn\u003e/#\u003cn\u003e numbers only; (7) what slowed you down: one line each, starting with 'Slowed:', naming the command, tool, rule or T number and what it cost (retries, a wait, a refusal), or 'Slowed: none' if nothing did. Do not restate what a task or message holds; cite its T or # number instead. A lasting lesson goes to `hl lesson add`, not here. If there is nothing, write the single word: nothing." },
  "park_timeout_s": { label: "Idle close", group: "Sessions", scopes: ["cluster","agent"], kind: "int", min: 0, default: 600 },
  "ignore_cache_expiry": { label: "Resume past cache expiry", group: "Sessions", scopes: ["cluster","agent"], kind: "bool", default: false },
  "bg_notice_s": { label: "Background work notice", group: "Sessions", scopes: ["cluster","agent"], kind: "int", min: 1, default: null },
  "bg_grace_s": { label: "Background work grace", group: "Sessions", scopes: ["cluster","agent"], kind: "int", min: 1, default: 300 },
  "bg_check_s": { label: "Background work check", group: "Sessions", scopes: ["cluster","agent"], kind: "int", min: 1, default: 600 },
  "notice_digest_s": { label: "Notice digest", group: "Sessions", scopes: ["cluster","agent"], kind: "int", min: 1, default: 300 },
  "move_background_wait_s": { label: "Move waits on background work", group: "Sessions", scopes: ["cluster","agent"], kind: "int", min: 0, default: 0 },
  "session_mode": { label: "Session mode", group: "Sessions", scopes: ["workspace","agent"], kind: "choice", choices: ["terminal","chat"], default: "" },
  "weight": { label: "Weight", group: "Sessions", scopes: ["agent"], kind: "choice", choices: ["light","heavy"], default: "light" },
  "repo": { label: "Repository", group: "Sessions", scopes: ["agent"], kind: "text", default: null, widens: "any" },
  "account_split": { label: "Account split", group: "Accounts", scopes: ["cluster","agent"], kind: "choice", choices: ["auto","manual"], default: "auto" },
  "usage_move_before_pct": { label: "Move before", group: "Accounts", scopes: ["cluster"], kind: "int", min: 0, max: 100, default: 90 },
  "pace_target_pct": { label: "Pace target", group: "Accounts", scopes: ["cluster"], kind: "int", min: 50, max: 100, default: 98 },
  "pace_burst_pct": { label: "Pace burst", group: "Accounts", scopes: ["cluster"], kind: "int", min: 0, max: 50, default: 10 },
  "subagent_pace_guard": { label: "Subagent pace guard", group: "Accounts", scopes: ["cluster"], kind: "bool", default: false },
  "accounts": { label: "Accounts", group: "Accounts", scopes: ["cluster","workspace"], kind: "list", default: null, widens: "add" },
  "host_active_cap": { label: "Agents at once", group: "Load", scopes: ["cluster"], kind: "int", min: 0, default: 0 },
  "load_per_core_pct": { label: "Load per core", group: "Load", scopes: ["cluster"], kind: "int", min: 0, default: 0 },
  "ram_free_min_pct": { label: "Least free memory", group: "Load", scopes: ["cluster"], kind: "int", min: 0, max: 100, default: 0 },
  "disk_free_min_gb": { label: "Least free disk", group: "Load", scopes: ["cluster"], kind: "int", min: 0, default: 0 },
  "agents_memory_max_gb": { label: "Agents' memory", group: "Load", scopes: ["cluster"], kind: "int", min: 0, default: 0 },
  "agent_cap": { label: "Agents at once in the workspace", group: "Load", scopes: ["cluster","workspace"], kind: "int", min: 0, default: null },
  "temp_workers": { label: "Seats", group: "Load", scopes: ["cluster"], kind: "choice", choices: ["auto","manual"], default: "auto" },
  "cluster_name": { label: "Name", group: "Cluster", scopes: ["cluster"], kind: "text", default: null },
  "node_build_auto": { label: "Update lent machines", group: "Cluster", scopes: ["cluster"], kind: "bool", default: true },
  "node_battery_switch": { label: "Battery switch", group: "Cluster", scopes: ["cluster"], kind: "bool", default: false },
  "node_reclaim_s": { label: "Take back sessions after", group: "Cluster", scopes: ["cluster"], kind: "int", min: 1, default: 1800 },
  "network_addresses": { label: "Network addresses", group: "Cluster", scopes: ["cluster"], kind: "list", default: null },
  "port_range": { label: "Port range", group: "Cluster", scopes: ["cluster"], kind: "text", default: null },
  "keep_awake": { label: "Keep awake", group: "Cluster", scopes: ["cluster"], kind: "choice", choices: ["off","on","working"], default: "off" },
  "reap_orphans": { label: "Reap orphans", group: "Cluster", scopes: ["cluster"], kind: "choice", choices: ["dry","on","off"], default: "dry" },
  "worktree_remove_on_sleep": { label: "Remove worktree on sleep", group: "Cluster", scopes: ["cluster"], kind: "bool", default: false },
  "dev_mode": { label: "Dev mode", group: "Cluster", scopes: ["cluster"], kind: "bool", default: false },
  "blocker_alarm": { label: "Blocker alarm", group: "Tasks", scopes: ["cluster"], kind: "bool", default: false },
  "blocker_alarm_s": { label: "Tell the holder after", group: "Tasks", scopes: ["cluster"], kind: "int", min: 1, default: 3600 },
  "blocker_alarm_opener_s": { label: "Tell the opener after", group: "Tasks", scopes: ["cluster"], kind: "int", min: 1, default: 14400 },
  "cost_ask_times": { label: "Ask why past times usual cost", group: "Tasks", scopes: ["cluster","agent"], kind: "int", min: 0, default: 0 },
  "chat_transcript_rows": { label: "Keep transcript rows", group: "Chat", scopes: ["cluster"], kind: "bool", default: false },
  "chat_refs_need_grant": { label: "Refs need access", group: "Chat", scopes: ["cluster"], kind: "bool", default: false, widens: "off" },
  "input_hold_idle_s": { label: "Input hold", group: "Chat", scopes: ["cluster"], kind: "int", min: 1, default: 600 },
  "push_allow": { label: "Allow", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_decide": { label: "Decide", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_review": { label: "Review", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_done": { label: "Done", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_by_hand": { label: "Do by hand", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_prompt_asked": { label: "Agent asks", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_task_done": { label: "Task done", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_stall": { label: "Agent stalls", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_account_out": { label: "Account out", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_only_away": { label: "Only when away", group: "Notifications", scopes: ["cluster"], kind: "bool", default: false, widens: "any" },
  "push_sound": { label: "Sound", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "icon": { label: "Icon", group: "Workspace", scopes: ["workspace"], kind: "text", default: "" },
  "tint": { label: "Tint", group: "Workspace", scopes: ["workspace"], kind: "int", min: 0, max: 5, default: null },
  "on": { label: "On", group: "Devices", scopes: ["device"], kind: "bool", default: true, widens: "on" },
  "cpu_limit_pct": { label: "CPU limit", group: "Devices", scopes: ["device"], kind: "int", min: 0, default: null, widens: "raise" },
  "label": { label: "Alias", group: "Account", scopes: ["account"], kind: "text", default: "" },
  "recover": { label: "Usage recovery", group: "Account", scopes: ["account"], kind: "bool", default: true },
  "paused": { label: "Paused", group: "Account", scopes: ["account"], kind: "bool", default: false, widens: "off" },
  "cycle": { label: "Month cycle", group: "Account", scopes: ["account"], kind: "bool", default: false },
  "cycle_end": { label: "Last day of the cycle", group: "Account", scopes: ["account"], kind: "text", default: null },
  "plan_fee": { label: "Plan fee", group: "Account", scopes: ["account"], kind: "number", min: 0, max: 100000, default: null },
  "look": { label: "Look", group: "General", scopes: ["agent"], kind: "int", min: 0, max: 24, default: null },
  "undo_s": { label: "Undo", group: "General", scopes: ["cluster"], kind: "int", min: 0, max: 30, default: 5 },
  "projects_folder": { label: "New project folder", group: "General", scopes: ["cluster"], kind: "text", default: null },
  "update_channel": { label: "Update channel", group: "General", scopes: ["device"], kind: "choice", choices: ["stable","nightly","canary"], default: null },
} as const satisfies Record<string, SettingDef>;

type Defs = typeof SETTINGS;
/** A key of the registry. */
export type RegistryKey = keyof Defs;
/** A key setting.set takes: the registry's, or env.<NAME> for an environment variable. */
export type SettingKey = RegistryKey | `env.${string}`;
type ValueOf<D> = D extends { kind: 'bool' } ? boolean
  : D extends { kind: 'int' | 'number' } ? number
  : D extends { kind: 'list' } ? string[]
  : D extends { choices: readonly (infer C)[] } ? C
  : string;
/** The value setting.set takes for key. */
export type SettingValue<K extends SettingKey> = K extends RegistryKey ? ValueOf<Defs[K]> : string;

/** Whether key is one setting.set takes. */
export const isSettingKey = (key: string): key is SettingKey => Object.hasOwn(SETTINGS, key) || /^env\.[A-Za-z_][A-Za-z0-9_]*$/.test(key);
