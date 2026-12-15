// The home settings' defaults, as the Go daemon has them.
import type { Settings } from '@handline/contract';

/** Every settings value at the Go daemon's default (go/internal/reads/settings.go). */
export const DEFAULTS: Settings['values'] = {
  dev_mode: false,
  cost_ask_times: 0,
  push_allow: true,
  push_decide: true,
  push_review: true,
  push_done: true,
  push_by_hand: true,
  push_sound: true,
  account_split: 'auto',
  block_screen_capture: false,
  compact_at_task_end: false,
  screencapture_via_handline: false,
  usage_policy: 'pace',
  cluster_name: 'Blue Harbor',
  network_addresses: null,
  keep_awake: 'off',
  reap_orphans: 'dry',
  default_model_claude: 'sonnet',
  default_effort_claude: 'medium',
  default_model_codex: '',
  default_effort_codex: 'medium',
  projects_folder: '/Users/me/Handline',
};
/** The efforts a model takes. */
export const EFFORTS = ['low', 'medium', 'high', 'xhigh', 'max'];
