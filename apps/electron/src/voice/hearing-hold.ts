// A hold the model hears: the helper's audio kept until release, then turned into words and told the way the system's words are, so
// the page's dictation needs nothing else. A cancel, a new hold or a reload drops it, and a late answer of a dropped hold is not told.
import type { ShellVoiceEvent } from '@handline/app-core/voice';
import type { Hearing } from '#src/voice/hearing.ts';

export class ModelHold {
  private chunks: Buffer[] | null = null;
  private n = 0;
  private recognisingN: number | null = null;
  private hearing: Pick<Hearing, 'recognise'>;
  private send: (e: ShellVoiceEvent) => void;
  private settled: () => void;

  /** `settled` is called once a hold's words or its failure is told. */
  constructor(hearing: Pick<Hearing, 'recognise'>, send: (e: ShellVoiceEvent) => void, settled: () => void) {
    this.hearing = hearing;
    this.send = send;
    this.settled = settled;
  }

  begin(): void {
    this.n++;
    this.chunks = [];
  }

  drop(): void {
    this.n++;
    this.chunks = null;
  }

  /** Whether a hold's words are being made: they no longer need the helper. */
  recognising(): boolean {
    return this.recognisingN === this.n;
  }

  /** Takes a helper event of the hold under way; false leaves it to the caller. A cancel's end is never this hold's: the shell drops
   *  a hold before it cancels it, so a late one is the hold before's. */
  take(e: Record<string, unknown>): boolean {
    if (e.ev === 'audio') {
      if (this.chunks && typeof e.pcm === 'string') this.chunks.push(Buffer.from(e.pcm, 'base64'));
      return true;
    }
    if (!this.chunks) return false;
    if (e.ev === 'ended' && e.reason === 'stopped') {
      this.finish(this.chunks);
      return true;
    }
    if ((e.ev === 'ended' && e.reason !== 'cancelled') || e.ev === 'denied' || e.ev === 'failed') this.chunks = null;
    return false;
  }

  private finish(chunks: Buffer[]): void {
    this.chunks = null;
    const n = this.n;
    this.recognisingN = n;
    const bytes = Buffer.concat(chunks);
    const samples = new Int16Array(bytes.length >> 1);
    for (let i = 0; i < samples.length; i++) samples[i] = bytes.readInt16LE(i * 2);
    this.send({ ev: 'recognising' });
    this.hearing.recognise(samples).then(
      (text) => {
        if (n !== this.n) return;
        if (text) this.send({ ev: 'final', text });
        this.send({ ev: 'ended', reason: 'stopped' });
        this.settled();
      },
      (err: unknown) => {
        if (n !== this.n) return;
        this.send({ ev: 'failed', message: err instanceof Error ? err.message : String(err) });
        this.settled();
      },
    );
  }
}
