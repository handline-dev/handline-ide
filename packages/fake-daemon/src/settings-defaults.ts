// The home settings' defaults: the registry's (contract/settings.gen.ts), and the fake's sample cluster name and folder.
import { SETTINGS, type SettingDef, type Settings } from '@handline/contract';

const registry: SettingDef[] = Object.values(SETTINGS);

/** Every settings value at its default, by config.yaml key; the cluster's name and new project folder are the fake's sample ones.
 * The team's update_channel is only a row of the registry here (settingsreg.ts). */
export const DEFAULTS = {
  ...Object.fromEntries(registry.flatMap((d) => (d.config && d.config !== 'update_channel' ? [[d.config, d.default]] : []))),
  cluster_name: 'Blue Harbor',
  projects_folder: '/Users/me/Handline',
} as Settings['values'];
/** The efforts a model takes. */
export const EFFORTS: readonly string[] = SETTINGS.effort.choices;
