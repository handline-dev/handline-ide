// The fake daemon's screen captures: screen.history and screen.picture over two fixed rows, and the apps always allowed (FakeCaptures).
import type { Methods, Prompt, Role, Timestamp, Topic } from '@handline/contract';
import { invalidParams } from '#src/errors.ts';

/** A 1 px PNG. */
const PIXEL = 'iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mP8z8BQDwAEhQGAhKmMIQAAAABJRU5ErkJggg==';

const history = (at: string): Methods['screen.history']['result'] => ({
  captures: [
    { id: 2, at, agent: 'alice', task: 7, app: 'Finder', title: 'Downloads', ok: true, status: 'ok', reason: '', has_picture: true },
    {
      id: 1,
      at,
      agent: 'bob',
      task: 0,
      app: 'Notes',
      title: '',
      ok: false,
      status: 'refused',
      reason: 'the capture of Notes was not allowed: private',
      has_picture: false,
    },
  ],
});

/** The answer to a capture read; null for any other method. */
export function screenCall(method: string, at: string): { value: unknown } | null {
  if (method === 'screen.history') return { value: history(at) };
  if (method === 'screen.picture') return { value: { mime: 'image/png', data: PIXEL } };
  return null;
}

/** What the list reads of the daemon: its events and its clock. */
interface Host {
  emit(topic: Topic, type: string): void;
  iso(): Timestamp;
}

type AlwaysApp = Methods['screen.always']['result']['apps'][number];
type Ok = (said: string, extra?: object) => object;

/** The apps always allowed, screen.icon by bundle id, and an Always allow answered on a capture prompt keeping its app. */
export class FakeCaptures {
  private apps: AlwaysApp[] = [];
  private readonly host: Host;
  constructor(host: Host) {
    this.host = host;
  }

  private changed = () => this.host.emit('agents', 'screen.always_changed');
  private iso = () => this.host.iso();

  owns = (method: string) => /^screen\.(icon|always|always_remove)$/.test(method);

  call(method: string, p: Record<string, unknown>, ok: Ok): unknown {
    if (method === 'screen.always') return { apps: this.apps };
    if (typeof p.bundle !== 'string' || !/^[A-Za-z0-9][A-Za-z0-9.-]*$/.test(p.bundle))
      throw invalidParams("bundle is an app's bundle id", 'bundle');
    if (method === 'screen.icon') return { mime: 'image/png', data: PIXEL };
    const removed = this.apps.some((a) => a.bundle === p.bundle);
    this.apps = this.apps.filter((a) => a.bundle !== p.bundle);
    if (removed) this.changed();
    return ok('Taken off.', { removed });
  }

  /** Puts an app on the list, as a seed's earlier answer. */
  seed(app: AlwaysApp): void {
    this.apps = [app, ...this.apps];
  }

  /** Keeps a capture prompt's app when the owner answers it always. */
  answered(prompt: Prompt | null | undefined, p: Record<string, unknown>, role: Role): void {
    const app = prompt?.source === 'capture' && prompt.id === p.prompt ? prompt.app : undefined;
    if (!app?.bundle || p.choice !== 'always' || role !== 'owner') return;
    this.apps = [
      { bundle: app.bundle, name: app.name, kind: prompt?.grant ?? 'capture', since: this.iso() },
      ...this.apps.filter((a) => a.bundle !== app.bundle),
    ];
    this.changed();
  }
}
