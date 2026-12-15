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
  "review_required": { label: "Review needed", group: "Review", scopes: ["cluster","workspace"], kind: "bool", default: null, widens: "off", surface: true },
  "summary_required": { label: "Summary needed", group: "Review", scopes: ["cluster","workspace"], kind: "bool", default: null, widens: "off", surface: true },
  "fold_required": { label: "Fold redone commits", group: "Review", scopes: ["cluster","workspace"], kind: "bool", default: null, widens: "off" },
  "land_by": { label: "Merged by", group: "Review", scopes: ["cluster","workspace"], kind: "text", default: null },
  "land_check": { label: "Merge check", group: "Review", scopes: ["cluster","workspace"], kind: "text", default: null, widens: "any" },
  "office_arrange": { label: "Who else arranges the office", group: "Town", scopes: ["cluster","workspace"], kind: "choice", choices: ["lead","team"], default: null, widens: "any" },
  "office_hang": { label: "Team hangs things in the office", group: "Town", scopes: ["cluster","workspace"], kind: "bool", default: null, widens: "any" },
  "block_screen_capture": { label: "Block captures", group: "Screen capture", scopes: ["cluster","agent"], kind: "bool", default: false, widens: "off", surface: true },
  "screencapture_via_handline": { label: "Captures go through Handline", group: "Screen capture", scopes: ["cluster"], kind: "bool", default: false, surface: true },
  "mode": { label: "Permission mode", group: "Claude Code", scopes: ["agent"], kind: "choice", choices: ["plan","default","acceptEdits","auto"], default: "auto", widens: "raise" },
  "mode_max": { label: "Highest permission mode", group: "Claude Code", scopes: ["cluster","workspace"], kind: "choice", choices: ["plan","default","acceptEdits","auto"], default: null, widens: "raise" },
  "tools_deny": { label: "Denied tools", group: "Claude Code", scopes: ["cluster","workspace"], kind: "list", default: null, widens: "remove" },
  "browser": { label: "Browser", group: "Claude Code", scopes: ["agent"], kind: "choice", choices: ["off","chrome"], default: "off", widens: "raise" },
  "sandbox": { label: "Sandbox", group: "Sandbox", scopes: ["agent"], kind: "bool", default: null, widens: "off" },
  "sandbox_allow": { label: "Sandbox allows", group: "Sandbox", scopes: ["agent"], kind: "text", default: "", widens: "add" },
  "compact_at_task_end": { label: "Compact at task end", group: "Compaction", scopes: ["cluster","agent"], kind: "bool", default: false, surface: true },
  "session_mode": { label: "Session mode", group: "Sessions", scopes: ["workspace","agent"], kind: "choice", choices: ["terminal","chat"], default: "" },
  "repo": { label: "Repository", group: "Sessions", scopes: ["agent"], kind: "text", default: null, widens: "any" },
  "account_split": { label: "Account split", group: "Accounts", scopes: ["cluster","agent"], kind: "choice", choices: ["auto","manual"], default: "auto" },
  "usage_policy": { label: "Usage policy", group: "Accounts", scopes: ["cluster"], kind: "choice", choices: ["pace","fast"], default: "pace" },
  "accounts": { label: "Accounts", group: "Accounts", scopes: ["cluster","workspace"], kind: "list", default: null, widens: "add" },
  "agent_cap": { label: "Agents at once in the workspace", group: "Load", scopes: ["cluster","workspace"], kind: "int", min: 0, default: null },
  "cluster_name": { label: "Name", group: "Cluster", scopes: ["cluster"], kind: "text", default: null },
  "network_addresses": { label: "Network addresses", group: "Cluster", scopes: ["cluster"], kind: "list", default: null },
  "keep_awake": { label: "Keep awake", group: "Cluster", scopes: ["cluster"], kind: "choice", choices: ["off","on","working"], default: "off" },
  "reap_orphans": { label: "Reap orphans", group: "Cluster", scopes: ["cluster"], kind: "choice", choices: ["dry","on","off"], default: "dry" },
  "dev_mode": { label: "Dev mode", group: "Cluster", scopes: ["cluster"], kind: "bool", default: false },
  "cost_ask_times": { label: "Ask why past times usual cost", group: "Tasks", scopes: ["cluster","agent"], kind: "int", min: 0, default: 0 },
  "push_allow": { label: "Allow", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_decide": { label: "Decide", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_review": { label: "Review", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_done": { label: "Done", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
  "push_by_hand": { label: "Do by hand", group: "Notifications", scopes: ["cluster"], kind: "bool", default: true, widens: "any" },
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
  "look": { label: "Look", group: "General", scopes: ["agent"], kind: "text", default: null },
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
