// Generated from go/internal/settingsreg (Defs) by its TestSettingsFilesAreCurrent; do not edit.
/* eslint-disable */

/** One setting of the registry; default is its built-in value. */
export type SettingDef = {
  label: string;
  group: string;
  scopes: readonly ("cluster" | "workspace" | "agent" | "device" | "account" | "person")[];
  kind: "bool" | "int" | "number" | "choice" | "text" | "list";
  choices?: readonly (string | number)[];
  min?: number;
  max?: number;
  default: unknown;
  surface?: true;
  /** The config.yaml key of the cluster value, for a setting that file or the board keeps. */
  config?: string;
  effect: "next_session" | "told" | "none";
};

/** Every setting of the registry by key, in the order the screens list them. */
export const SETTINGS = {
  "model": { label: "Model", group: "Runs on", scopes: ["cluster","agent"], kind: "text", default: "sonnet", surface: true, effect: "next_session", config: "default_model_claude" },
  "effort": { label: "Effort", group: "Runs on", scopes: ["cluster","agent"], kind: "choice", choices: ["low","medium","high","xhigh","max"], default: "medium", surface: true, effect: "next_session", config: "default_effort_claude" },
  "context_k": { label: "Context limit", group: "Cost", scopes: ["agent"], kind: "int", min: 20, max: 2000, default: 300, effect: "none" },
  "default_model_codex": { label: "Codex model", group: "Cost", scopes: ["cluster"], kind: "text", default: "", effect: "next_session", config: "default_model_codex" },
  "default_effort_codex": { label: "Codex effort", group: "Cost", scopes: ["cluster"], kind: "choice", choices: ["low","medium","high","xhigh","max"], default: "medium", effect: "next_session", config: "default_effort_codex" },
  "review_required": { label: "Review needed", group: "Review", scopes: ["cluster","workspace"], kind: "bool", default: null, surface: true, effect: "told" },
  "summary_required": { label: "Summary needed", group: "Review", scopes: ["cluster","workspace"], kind: "bool", default: null, surface: true, effect: "told" },
  "fold_required": { label: "Fold redone commits", group: "Review", scopes: ["cluster","workspace"], kind: "bool", default: null, effect: "told" },
  "land_by": { label: "Merged by", group: "Review", scopes: ["cluster","workspace"], kind: "text", default: null, effect: "told" },
  "land_check": { label: "Merge check", group: "Review", scopes: ["cluster","workspace"], kind: "text", default: null, effect: "told" },
  "handoff_check": { label: "Handoff check", group: "Review", scopes: ["cluster","workspace"], kind: "text", default: null, effect: "told" },
  "screen_check_by": { label: "Screen checked by", group: "Review", scopes: ["cluster","workspace"], kind: "text", default: null, effect: "told" },
  "office_arrange": { label: "Who else arranges the office", group: "Town", scopes: ["cluster","workspace"], kind: "choice", choices: ["lead","team"], default: null, effect: "told" },
  "office_hang": { label: "Team hangs things in the office", group: "Town", scopes: ["cluster","workspace"], kind: "bool", default: null, effect: "told" },
  "mode": { label: "Permission mode", group: "Claude Code", scopes: ["agent"], kind: "choice", choices: ["plan","default","acceptEdits","auto"], default: "auto", effect: "next_session" },
  "mode_max": { label: "Highest permission mode", group: "Claude Code", scopes: ["cluster","workspace"], kind: "choice", choices: ["plan","default","acceptEdits","auto"], default: null, effect: "next_session" },
  "tools_deny": { label: "Denied tools", group: "Claude Code", scopes: ["cluster","workspace"], kind: "list", default: null, effect: "next_session" },
  "browser": { label: "Browser", group: "Claude Code", scopes: ["agent"], kind: "choice", choices: ["off","chrome"], default: "off", effect: "next_session" },
  "sandbox": { label: "Sandbox", group: "Sandbox", scopes: ["agent"], kind: "bool", default: null, effect: "next_session" },
  "sandbox_allow": { label: "Sandbox allows", group: "Sandbox", scopes: ["agent"], kind: "text", default: "", effect: "next_session" },
  "compact_at_task_end": { label: "Compact at task end", group: "Compaction", scopes: ["cluster","agent"], kind: "bool", default: false, surface: true, effect: "none", config: "compact_at_task_end" },
  "session_mode": { label: "Session mode", group: "Sessions", scopes: ["workspace","agent"], kind: "choice", choices: ["terminal","chat"], default: "", effect: "next_session" },
  "repo": { label: "Repository", group: "Sessions", scopes: ["agent"], kind: "text", default: null, effect: "next_session" },
  "account_split": { label: "Place agents on the account with room", group: "Accounts", scopes: ["person"], kind: "choice", choices: ["auto","manual"], default: "manual", effect: "none" },
  "usage_policy": { label: "Use accounts", group: "Accounts", scopes: ["cluster"], kind: "choice", choices: ["pace","fast"], default: "pace", effect: "none", config: "usage_policy" },
  "pace_ahead_pts": { label: "Weekly run-ahead", group: "Accounts", scopes: ["cluster"], kind: "choice", choices: ["0","10","20","30"], default: "10", effect: "none", config: "pace_ahead_pts" },
  "accounts": { label: "Accounts", group: "Accounts", scopes: ["cluster","workspace"], kind: "list", default: null, effect: "told" },
  "agent_cap": { label: "Agents at once in the workspace", group: "Load", scopes: ["cluster","workspace"], kind: "int", min: 0, default: null, effect: "told" },
  "cluster_name": { label: "Name", group: "Cluster", scopes: ["cluster"], kind: "text", default: null, effect: "none", config: "cluster_name" },
  "network_addresses": { label: "Network addresses", group: "Cluster", scopes: ["cluster"], kind: "list", default: null, effect: "none", config: "network_addresses" },
  "keep_awake": { label: "Keep awake", group: "Cluster", scopes: ["cluster"], kind: "choice", choices: ["off","on","working"], default: "off", effect: "none", config: "keep_awake" },
  "dev_mode": { label: "Dev mode", group: "Cluster", scopes: ["cluster"], kind: "bool", default: false, effect: "none", config: "dev_mode" },
  "slow_watch": { label: "Watch for slowness", group: "Cluster", scopes: ["cluster"], kind: "bool", default: false, effect: "none", config: "slow_watch" },
  "read_deadline": { label: "Read deadline", group: "Cluster", scopes: ["cluster"], kind: "choice", choices: ["off","10s","30s","1m","5m"], default: "off", effect: "none", config: "read_deadline" },
  "push_sound": { label: "Sound", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, effect: "none", config: "push_sound" },
  "icon": { label: "Icon", group: "Workspace", scopes: ["workspace"], kind: "text", default: "", effect: "none" },
  "tint": { label: "Tint", group: "Workspace", scopes: ["workspace"], kind: "int", min: 0, max: 5, default: null, effect: "none" },
  "cpu_limit_pct": { label: "CPU limit", group: "Devices", scopes: ["device"], kind: "int", choices: [25,50,75,90], min: 0, default: 90, effect: "none" },
  "cellular_limit": { label: "Limit on cellular data", group: "Devices", scopes: ["device"], kind: "bool", default: true, effect: "none" },
  "own_tasks": { label: "Start my tasks here", group: "Devices", scopes: ["device"], kind: "choice", choices: ["first","when_full","picked"], default: "when_full", effect: "none" },
  "share": { label: "Share", group: "Sharing", scopes: ["device"], kind: "choice", choices: ["off","team"], default: null, effect: "none" },
  "label": { label: "Alias", group: "Account", scopes: ["account"], kind: "text", default: "", effect: "none" },
  "recover": { label: "Usage recovery", group: "Account", scopes: ["account"], kind: "bool", default: true, effect: "none" },
  "paused": { label: "Paused", group: "Account", scopes: ["account"], kind: "bool", default: false, effect: "none" },
  "cycle": { label: "Month cycle", group: "Account", scopes: ["account"], kind: "bool", default: false, effect: "none" },
  "cycle_end": { label: "Last day of the cycle", group: "Account", scopes: ["account"], kind: "text", default: null, effect: "none" },
  "plan_fee": { label: "Plan fee", group: "Account", scopes: ["account"], kind: "number", min: 0, max: 100000, default: null, effect: "none" },
  "look": { label: "Look", group: "General", scopes: ["agent"], kind: "text", default: null, effect: "none" },
  "projects_folder": { label: "New workspace folder", group: "General", scopes: ["cluster"], kind: "text", default: null, effect: "none", config: "projects_folder" },
  "recent_asks": { label: "Recent asks", group: "General", scopes: ["cluster"], kind: "bool", default: true, effect: "none", config: "recent_asks" },
  "update_channel": { label: "Update channel", group: "General", scopes: ["cluster"], kind: "choice", choices: ["stable","nightly","canary"], default: null, effect: "none", config: "update_channel" },
} as const satisfies Record<string, SettingDef>;

/** What every environment variable (env.<NAME>) is in the registry; its label is its name and it has no default of its own. */
export const ENV_SETTING = { group: "Environment", scopes: ["cluster","workspace","agent"], kind: "text", effect: "next_session" } as const;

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
