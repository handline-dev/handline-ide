// window.handline.voice wired to Electron: the helper as a child process, its events to the app window, System Settings.
import { spawn } from 'node:child_process';
import fs from 'node:fs';
import { createInterface } from 'node:readline';
import { app, ipcMain, shell, type WebContents } from 'electron';
import { CHANNELS } from '#src/bridge.ts';
import { toPage } from '#src/page-port/main.ts';
import { ShellVoiceCalls, type VoiceChild } from '#src/voice/calls.ts';
import { hearing as modelHearing } from '#src/voice/hearing-app.ts';
import { naturalVoice } from '#src/voice/natural-app.ts';

/** `helper` is the bundle's handline-voice, or the one build.ts made beside main.cjs in a checkout; without it every call answers
 * unavailable. */
export function handleVoice(origin: string, helper: string, window: () => WebContents | null): void {
  const natural = naturalVoice((s) => toPage(window(), CHANNELS.voiceEvent, { ev: 'natural', natural: s }));
  const languages = () => app.getPreferredSystemLanguages();
  const hearing = modelHearing(languages, (s) => toPage(window(), CHANNELS.voiceEvent, { ev: 'hearing', hearing: s }));
  app.on('will-quit', () => {
    natural.hush();
    natural.stopWorker();
    hearing.stopWorker();
  });
  const calls = new ShellVoiceCalls(origin, {
    natural,
    hearing,
    platform: process.platform,
    helper: fs.existsSync(helper) ? helper : null,
    start(file): VoiceChild {
      const p = spawn(file, [], { stdio: ['pipe', 'pipe', 'ignore'] });
      p.stdin.on('error', () => undefined);
      const lines = createInterface({ input: p.stdout });
      return {
        write: (line) => {
          if (!p.stdin.writable) throw new Error('the speech helper is not running');
          p.stdin.write(line);
        },
        onLine: (f) => lines.on('line', f),
        onExit: (f) => {
          let told = false;
          const once = () => {
            if (!told) f();
            told = true;
          };
          p.on('error', once);
          p.on('exit', once);
        },
      };
    },
    languages,
    send: (e) => toPage(window(), CHANNELS.voiceEvent, e),
    openExternal: (url) => shell.openExternal(url),
  });
  // A page that reloads or closes leaves no microphone open and no voice speaking.
  const watched = new WeakSet<WebContents>();
  const watch = (w: WebContents) => {
    if (watched.has(w)) return;
    watched.add(w);
    w.on('did-start-navigation', (d) => d.isMainFrame && !d.isSameDocument && calls.reset());
    w.once('destroyed', () => calls.reset());
  };
  ipcMain.handle(CHANNELS.voiceLanguage, (e) => calls.language(e));
  ipcMain.handle(CHANNELS.voiceListen, (e, lang) => {
    watch(e.sender);
    return calls.listen(e, lang);
  });
  ipcMain.handle(CHANNELS.voiceEnd, (e, how) => calls.end(e, how));
  ipcMain.handle(CHANNELS.voiceVoices, (e) => calls.voices(e));
  ipcMain.handle(CHANNELS.voiceSay, (e, arg) => {
    watch(e.sender);
    return calls.say(e, arg);
  });
  ipcMain.handle(CHANNELS.voiceSpeech, (e, what) => calls.speech(e, what));
  ipcMain.handle(CHANNELS.voiceSettings, (e, what) => calls.openSettings(e, what));
  ipcMain.handle(CHANNELS.voiceNatural, (e) => calls.natural(e));
  ipcMain.handle(CHANNELS.voiceSetNatural, (e, arg) => calls.setNatural(e, arg));
  ipcMain.handle(CHANNELS.voiceNaturalModel, (e, what) => calls.naturalModel(e, what));
  ipcMain.handle(CHANNELS.voiceHearing, (e) => calls.hearing(e));
  ipcMain.handle(CHANNELS.voiceSetHearing, (e, engine) => calls.setHearing(e, engine));
  ipcMain.handle(CHANNELS.voiceSetHearingLanguage, (e, language) => calls.setHearingLanguage(e, language));
  ipcMain.handle(CHANNELS.voiceHearingModel, (e, what) => calls.hearingModel(e, what));
}
