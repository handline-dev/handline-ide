// The shell's side of window.handline.voice: the page's calls checked and passed to handline-voice (tools/voice), the helper that
// hears and speaks with macOS's own speech or records a hold for the speech model (hearing.ts), and its events sent back to the page. The helper starts at the first call and is started
// again after it exits; a reading it leaves unfinished is told as an error.
import type { Fail } from '@handline/app-core/shared';
import type { ShellVoiceEvent } from '@handline/app-core/voice';
import { bad, fromWindow, type Sender } from '#src/bridge.ts';
import { isEngine, isLanguageTag, type Hearing, type HearingState } from '#src/voice/hearing.ts';
import { ModelHold } from '#src/voice/hearing-hold.ts';
import { isSpeed, PRESETS, type NaturalState, type NaturalVoice, type Prefs } from '#src/voice/natural.ts';

export interface VoiceChild {
  write(line: string): void;
  onLine(f: (line: string) => void): void;
  onExit(f: () => void): void;
}

export interface VoiceDeps {
  platform: string;
  /** The helper's path; null when this build has none. */
  helper: string | null;
  start(path: string): VoiceChild;
  /** The system's preferred languages, first first. */
  languages(): string[];
  /** Sends an event to the app window. */
  send(e: ShellVoiceEvent): void;
  openExternal(url: string): Promise<void>;
  voicesMs?: number;
  /** The natural voice (natural.ts): it reads what it handles, the helper the rest. */
  natural?: Pick<NaturalVoice, 'state' | 'set' | 'handles' | 'say' | 'pause' | 'resume' | 'hush' | 'download' | 'cancel' | 'remove'>;
  /** Voice input's engine (hearing.ts): a hold it takes is recorded by the helper and heard by its model. */
  hearing?: Pick<Hearing, 'state' | 'set' | 'setLanguage' | 'download' | 'cancel' | 'remove' | 'takesHold' | 'recognise'>;
}

type Done = { ok: true } | Fail<'bad_request' | 'unavailable'>;

const MAX_TEXT = 4000;
const MAX_VOICE = 200;
const PANE = {
  microphone: 'x-apple.systempreferences:com.apple.preference.security?Privacy_Microphone',
  speech: 'x-apple.systempreferences:com.apple.preference.security?Privacy_SpeechRecognition',
} as const;
const EVENTS = new Set(['started', 'partial', 'final', 'level', 'ended', 'denied', 'failed', 'said']);

interface Say {
  n: number;
  text: string;
  voice: string | null;
  lang: string;
  nextText?: string;
}

function isSay(arg: unknown): arg is Say {
  const a = (arg ?? {}) as Record<string, unknown>;
  const keys = Object.keys(a).sort().join(',');
  const exact = (keys === 'lang,n,text,voice' || keys === 'lang,n,nextText,text,voice') && Number.isSafeInteger(a.n);
  const text = (value: unknown) => typeof value === 'string' && value.length <= MAX_TEXT;
  const texts = text(a.text) && (a.nextText === undefined || text(a.nextText));
  const voice = a.voice === null || (typeof a.voice === 'string' && a.voice.length <= MAX_VOICE);
  const lang = isLanguageTag(a.lang);
  return exact && texts && voice && lang;
}

function isPrefs(arg: unknown): Partial<Prefs> | null {
  const a = (arg ?? {}) as Record<string, unknown>;
  if (typeof arg !== 'object' || !Object.keys(a).length || Object.keys(a).some((k) => !['voice', 'speed', 'asked'].includes(k)))
    return null;
  if (a.voice !== undefined && a.voice !== 'system' && !PRESETS.includes(a.voice as never)) return null;
  if (a.speed !== undefined && !isSpeed(a.speed)) return null;
  if (a.asked !== undefined && a.asked !== true) return null;
  return a;
}

export class ShellVoiceCalls {
  private child: VoiceChild | null = null;
  private saying = new Set<number>();
  private listening = false;
  private wantVoices: ((v: unknown) => void)[] = [];
  private origin: string;
  private d: VoiceDeps;
  private held: ModelHold | null;

  constructor(origin: string, d: VoiceDeps) {
    this.origin = origin;
    this.d = d;
    this.held = d.hearing ? new ModelHold(d.hearing, d.send, () => (this.listening = false)) : null;
  }

  language(e: Sender): { ok: true; language: string } | Fail<'bad_request' | 'unavailable'> {
    const no = this.refuse(e);
    if (no) return no;
    return { ok: true, language: this.d.languages().find(isLanguageTag) ?? 'en-US' };
  }

  listen(e: Sender, lang: unknown): Done {
    const no = this.refuse(e);
    if (no) return no;
    if (!isLanguageTag(lang)) return bad('listen takes a language tag such as ko-KR');
    this.listening = true;
    this.held?.drop();
    if (!this.d.hearing?.takesHold()) {
      return this.op({ op: 'listen', lang: this.d.hearing?.state().language ?? lang });
    }
    this.held!.begin();
    return this.op({ op: 'record' });
  }

  end(e: Sender, how: unknown): Done {
    const no = this.refuse(e);
    if (no) return no;
    if (how !== 'stop' && how !== 'cancel') return bad('end takes stop or cancel');
    if (how === 'cancel') this.held?.drop();
    return this.op({ op: how });
  }

  async voices(e: Sender): Promise<{ ok: true; voices: unknown[] } | Fail<'bad_request' | 'unavailable'>> {
    const no = this.refuse(e);
    if (no) return no;
    const sent = this.op({ op: 'voices' });
    if (!sent.ok) return sent;
    const voices = await new Promise<unknown>((resolve) => {
      this.wantVoices.push(resolve);
      setTimeout(() => resolve(null), this.d.voicesMs ?? 5000);
    });
    return Array.isArray(voices) ? { ok: true, voices } : { ok: false, code: 'unavailable', message: 'the voices did not come' };
  }

  say(e: Sender, arg: unknown): Done {
    const no = this.refuse(e);
    if (no) return no;
    if (!isSay(arg)) return bad(`say takes { n, text, voice (an id or null), lang, nextText? } (at most ${MAX_TEXT} characters per text)`);
    const natural = this.d.natural;
    if (natural?.handles(arg.lang)) {
      if (this.child) this.op({ op: 'hush' });
      natural.say(arg, (error) => this.d.send({ ev: 'said', n: arg.n, ...(error ? { error } : {}) }));
      return { ok: true };
    }
    natural?.hush();
    const { n, text, voice, lang } = arg;
    const r = this.op({ op: 'say', n, text, voice, lang, speed: natural?.state().speed ?? 1 });
    if (r.ok) this.saying.add(arg.n);
    return r;
  }

  speech(e: Sender, what: unknown): Done {
    const no = this.refuse(e);
    if (no) return no;
    if (what !== 'pause' && what !== 'resume' && what !== 'hush') return bad('speech takes pause, resume or hush');
    if (what === 'hush') this.saying.clear();
    if (what === 'pause') this.d.natural?.pause();
    else if (what === 'resume') this.d.natural?.resume();
    else this.d.natural?.hush();
    return this.child ? this.op({ op: what }) : { ok: true };
  }

  natural(e: Sender): { ok: true; natural: NaturalState } | Fail<'bad_request' | 'unavailable'> {
    const no = this.refuse(e) ?? this.noNatural();
    if (no) return no;
    return { ok: true, natural: this.d.natural!.state() };
  }

  setNatural(e: Sender, arg: unknown): Done {
    const no = this.refuse(e) ?? this.noNatural();
    if (no) return no;
    const p = isPrefs(arg);
    if (!p) return bad(`setNatural takes { voice (system or ${PRESETS.join(', ')}), speed (0.8 to 1.5), asked (true) }, any of them`);
    this.d.natural!.set(p);
    return { ok: true };
  }

  naturalModel(e: Sender, what: unknown): Done {
    const no = this.refuse(e) ?? this.noNatural();
    if (no) return no;
    const n = this.d.natural!;
    if (what === 'download') void n.download();
    else if (what === 'cancel') n.cancel();
    else if (what === 'remove') n.remove();
    else return bad('naturalModel takes download, cancel or remove');
    return { ok: true };
  }

  hearing(e: Sender): { ok: true; hearing: HearingState } | Fail<'bad_request' | 'unavailable'> {
    const no = this.refuse(e) ?? this.noHearing();
    if (no) return no;
    return { ok: true, hearing: this.d.hearing!.state() };
  }

  setHearing(e: Sender, engine: unknown): Done {
    const no = this.refuse(e) ?? this.noHearing();
    if (no) return no;
    if (!isEngine(engine)) return bad('setHearing takes apple, fast or best');
    if (engine === 'fast') return { ok: false, code: 'unavailable', message: 'fast engine not built' };
    this.d.hearing!.set(engine);
    return { ok: true };
  }

  setHearingLanguage(e: Sender, language: unknown): Done {
    const no = this.refuse(e) ?? this.noHearing();
    if (no) return no;
    if (!this.d.hearing!.setLanguage(language)) return bad('setHearingLanguage takes a preferred language or null');
    return { ok: true };
  }

  hearingModel(e: Sender, what: unknown): Done {
    const no = this.refuse(e) ?? this.noHearing();
    if (no) return no;
    const h = this.d.hearing!;
    if (what === 'download') void h.download();
    else if (what === 'cancel') h.cancel();
    else if (what === 'remove') h.remove();
    else return bad('hearingModel takes download, cancel or remove');
    return { ok: true };
  }

  async openSettings(e: Sender, what: unknown): Promise<Done> {
    const no = this.refuse(e);
    if (no) return no;
    if (what !== 'microphone' && what !== 'speech') return bad('openSettings takes microphone or speech');
    try {
      await this.d.openExternal(PANE[what]);
      return { ok: true };
    } catch (err) {
      return {
        ok: false,
        code: 'unavailable',
        message: `System Settings did not open: ${err instanceof Error ? err.message : String(err)}`,
      };
    }
  }

  /** The page went away (a reload, a closed window): its hold and its reading end with it. */
  reset(): void {
    this.d.natural?.hush();
    this.held?.drop();
    if (!this.child) return;
    this.saying.clear();
    this.listening = false;
    this.op({ op: 'cancel' });
    this.op({ op: 'hush' });
  }

  private refuse(e: Sender): Fail<'bad_request' | 'unavailable'> | null {
    if (!fromWindow(e, this.origin)) return bad('not from the app window');
    if (this.d.platform !== 'darwin' || !this.d.helper) return { ok: false, code: 'unavailable', message: 'no speech on this device' };
    return null;
  }

  private noNatural(): Fail<'unavailable'> | null {
    return this.d.natural ? null : { ok: false, code: 'unavailable', message: 'no natural voice in this build' };
  }

  private noHearing(): Fail<'unavailable'> | null {
    return this.d.hearing ? null : { ok: false, code: 'unavailable', message: 'no speech model in this build' };
  }

  private op(cmd: Record<string, unknown>): Done {
    try {
      this.started().write(JSON.stringify(cmd) + '\n');
      return { ok: true };
    } catch (err) {
      return { ok: false, code: 'unavailable', message: `speech did not start: ${err instanceof Error ? err.message : String(err)}` };
    }
  }

  private started(): VoiceChild {
    if (this.child) return this.child;
    const child = this.d.start(this.d.helper!);
    this.child = child;
    child.onLine((line) => {
      if (this.child === child) this.heard(line);
    });
    child.onExit(() => {
      if (this.child !== child) return;
      this.child = null;
      for (const n of this.saying) this.d.send({ ev: 'said', n, error: 'speech stopped' });
      this.saying.clear();
      if (this.listening && !this.held?.recognising()) this.d.send({ ev: 'failed', message: 'speech stopped' });
      this.listening = false;
      this.wantVoices.splice(0).forEach((f) => f(null));
    });
    return child;
  }

  private heard(line: string): void {
    let e: Record<string, unknown>;
    try {
      e = JSON.parse(line) as Record<string, unknown>;
    } catch {
      return;
    }
    if (e.ev === 'voices') return this.wantVoices.splice(0).forEach((f) => f(e.voices));
    if (this.held?.take(e)) return;
    if (typeof e.ev !== 'string' || !EVENTS.has(e.ev)) return;
    if (e.ev === 'said') this.saying.delete(e.n as number);
    if (e.ev === 'ended' || e.ev === 'denied' || (e.ev === 'failed' && this.listening)) this.listening = false;
    this.d.send(e as ShellVoiceEvent);
  }
}
