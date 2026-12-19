// A sound attachment played in place with expo-audio. The silent switch mutes it, as it mutes other media on the phone, and other
// apps' audio pauses while it plays.
import { useCallback } from 'react';
import { setAudioModeAsync, useAudioPlayer, useAudioPlayerStatus } from 'expo-audio';

export interface Sound {
  /** False until the file at `url` is read enough to play. */
  loaded: boolean;
  playing: boolean;
  /** Seconds. */
  at: number;
  /** Seconds; 0 until known. */
  duration: number;
  /** Plays from where it stopped, or from the start once it has ended; pauses while playing. */
  toggle(): void;
  seek(seconds: number): void;
}

/** Plays the file at `url` (a file:// address, as useAttachmentUrl gives). A null url gives a player that is not loaded. */
export function useSound(url: string | null): Sound {
  const player = useAudioPlayer(url);
  const status = useAudioPlayerStatus(player);
  const ended = status.duration > 0 && status.currentTime >= status.duration;
  const toggle = useCallback(() => {
    if (player.playing) return player.pause();
    const mode = setAudioModeAsync({ playsInSilentMode: false, interruptionMode: 'doNotMix' }).catch(() => undefined);
    void mode.then(async () => {
      if (ended) await player.seekTo(0);
      player.play();
    });
  }, [player, ended]);
  const seek = useCallback((seconds: number) => void player.seekTo(seconds), [player]);
  return { loaded: status.isLoaded, playing: status.playing, at: status.currentTime, duration: status.duration, toggle, seek };
}
