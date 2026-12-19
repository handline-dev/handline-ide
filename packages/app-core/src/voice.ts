// An app's one reader and one dictation, on its platform's speaker and listener: a hold stops the reading.
import { createDictation, type Dictation, type Listener } from '#src/voice-dictation.ts';
import { createReader, type Reader, type Speaker } from '#src/voice-reader.ts';
import { shellListener, shellSpeaker, type ShellVoice } from '#src/voice-shell.ts';

export interface Voice {
  reader: Reader;
  dictation: Dictation;
}

/** `device` is the device's language, e.g. ko-KR: what is listened for, and the voice of text whose letters do not say. */
export function createVoice(p: { speaker: Speaker; listener: Listener; device: string }): Voice {
  const reader = createReader(p.speaker, { device: p.device });
  return { reader, dictation: createDictation(p.listener, { device: p.device, reader }) };
}

/** The Mac app's, on window.handline.voice. */
export async function voiceOfShell(v: ShellVoice): Promise<Voice> {
  const r = await v.language();
  return createVoice({ speaker: shellSpeaker(v), listener: shellListener(v), device: r.ok ? r.language : 'en-US' });
}
