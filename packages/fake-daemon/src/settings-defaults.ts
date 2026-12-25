// The home settings' defaults: the registry's (contract/settings.gen.ts), and the fake's sample cluster name and folder.
import { SETTINGS, type Settings } from '@handline/contract';

/** Every settings value at its default; the cluster's name and new project folder are the fake's sample ones. */
export const DEFAULTS: Settings['values'] = {
  dev_mode: SETTINGS.dev_mode.default,
  push_allow: SETTINGS.push_allow.default,
  push_decide: SETTINGS.push_decide.default,
  push_review: SETTINGS.push_review.default,
  push_done: SETTINGS.push_done.default,
  push_by_hand: SETTINGS.push_by_hand.default,
  push_sound: SETTINGS.push_sound.default,
  compact_at_task_end: SETTINGS.compact_at_task_end.default,
  usage_policy: SETTINGS.usage_policy.default,
  pace_ahead_pts: SETTINGS.pace_ahead_pts.default,
  cluster_name: 'Blue Harbor',
  network_addresses: SETTINGS.network_addresses.default,
  keep_awake: SETTINGS.keep_awake.default,
  read_deadline: SETTINGS.read_deadline.default,
  sharing: SETTINGS.sharing.default,
  default_model_claude: SETTINGS.model.default,
  default_effort_claude: SETTINGS.effort.default,
  default_model_codex: SETTINGS.default_model_codex.default,
  default_effort_codex: SETTINGS.default_effort_codex.default,
  projects_folder: '/Users/me/Handline',
  recent_asks: SETTINGS.recent_asks.default,
};
/** The efforts a model takes. */
export const EFFORTS: readonly string[] = SETTINGS.effort.choices;
