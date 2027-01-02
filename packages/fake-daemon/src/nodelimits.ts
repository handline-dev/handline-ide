// The fake daemon's machine limits, by device id: the CPU limit (cpu_limit_pct, the default until set), the limit on cellular data
// (cellular_limit, on until turned off) and where it comes for its person's tasks (own_tasks, the default until set).
import { SETTINGS } from '@handline/contract';
import { badRequest } from '#src/errors.ts';

type OwnTasks = (typeof SETTINGS.own_tasks.choices)[number];

export class FakeNodeLimits {
  private cpu = new Map<string, number>();
  private cellularOff = new Set<string>();
  private own = new Map<string, OwnTasks>();
  private device: (node: string) => string | undefined;
  private person: (device: string) => string | undefined;

  /** device answers the device lending node. */
  constructor(device: (node: string) => string | undefined, person: (device: string) => string | undefined) {
    this.device = device;
    this.person = person;
  }

  cpuOf = (device: string): number => this.cpu.get(device) ?? SETTINGS.cpu_limit_pct.default;
  cellularOf = (device: string): boolean => !this.cellularOff.has(device);
  ownOf = (device: string): OwnTasks => this.own.get(device) ?? SETTINGS.own_tasks.default;

  /** setting.set of either on a device: null (a reset) is the default CPU limit, or the cellular limit on. */
  set(device: string, key: string, value: unknown): void {
    if (key === 'cellular_limit') {
      if (value === false) this.cellularOff.add(device);
      else this.cellularOff.delete(device);
      return;
    }
    if (key === 'own_tasks') {
      const choices: readonly unknown[] = SETTINGS.own_tasks.choices;
      if (value !== null && !choices.includes(value))
        throw badRequest(`own_tasks is one of ${choices.join(', ')}; reset it for the default, ${SETTINGS.own_tasks.default}`, 'value');
      this.clearSolo(device);
      if (value === null) this.own.delete(device);
      else this.own.set(device, value as OwnTasks);
      return;
    }
    const cpus: readonly number[] = SETTINGS.cpu_limit_pct.choices;
    if (value !== null && !cpus.includes(value as number))
      throw badRequest(`cpu_limit_pct is one of ${cpus.join(', ')}; reset it for the default, ${SETTINGS.cpu_limit_pct.default}`, 'value');
    if (value === null) this.cpu.delete(device);
    else this.cpu.set(device, value as number);
  }

  /** A pick on device ends the Solo on its person's other devices. */
  private clearSolo(device: string): void {
    const person = this.person(device);
    for (const [other, choice] of this.own) {
      if (person && other !== device && choice === 'solo' && this.person(other) === person) this.own.delete(other);
    }
  }

  /** settings.list's own_tasks row of node. */
  ownRow = <T extends { value?: unknown; differs?: boolean }>(r: T, node: string): T => {
    const value = this.ownOf(this.device(node) ?? '');
    return { ...r, value, differs: value !== SETTINGS.own_tasks.default };
  };

  /** settings.list's cellular_limit row of node. */
  cellularRow = <T extends { value?: unknown; differs?: boolean }>(r: T, node: string): T => {
    const value = this.cellularOf(this.device(node) ?? '');
    return { ...r, value, differs: !value };
  };
}
