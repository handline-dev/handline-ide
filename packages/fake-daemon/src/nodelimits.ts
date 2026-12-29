// The fake daemon's machine limits, by device id: the CPU limit (cpu_limit_pct, none until set) and the limit on cellular data
// (cellular_limit, on until turned off).
import { SETTINGS } from '@handline/contract';
import { badRequest } from '#src/errors.ts';

export class FakeNodeLimits {
  private cpu = new Map<string, number>();
  private cellularOff = new Set<string>();
  private device: (node: string) => string | undefined;

  /** device answers the device lending node. */
  constructor(device: (node: string) => string | undefined) {
    this.device = device;
  }

  cpuOf = (device: string): number | null => this.cpu.get(device) ?? null;
  cellularOf = (device: string): boolean => !this.cellularOff.has(device);

  /** setting.set of either on a device: null (a reset) is no CPU limit, or the cellular limit on. */
  set(device: string, key: string, value: unknown): void {
    if (key === 'cellular_limit') {
      if (value === false) this.cellularOff.add(device);
      else this.cellularOff.delete(device);
      return;
    }
    const cpus: readonly number[] = SETTINGS.cpu_limit_pct.choices;
    if (value !== null && !cpus.includes(value as number))
      throw badRequest(`cpu_limit_pct is one of ${cpus.join(', ')}; reset it for no limit`, 'value');
    if (value === null) this.cpu.delete(device);
    else this.cpu.set(device, value as number);
  }

  /** settings.list's cellular_limit row of node. */
  cellularRow = <T extends { value?: unknown; differs?: boolean }>(r: T, node: string): T => {
    const value = this.cellularOf(this.device(node) ?? '');
    return { ...r, value, differs: !value };
  };
}
