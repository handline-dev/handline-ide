// Daemon text names agents as <@key> tokens; Markdown renders them, and plain-text spots go through these.
import { previewText, renderRefs } from '@handline/app-core/shared';
import { useDirectory } from '@handline/app-data';
import { useCallback } from 'react';

/** Writes each <@key> in a daemon string as the name it stands for. */
export function useRefs(): (text: string) => string {
  const dir = useDirectory();
  return useCallback((text: string) => renderRefs(dir, text), [dir]);
}

/** Stored text as a one-line preview (previewText): every snippet, quote and card line of stored text goes through this. */
export function usePreview(): (text: string | null | undefined) => string {
  const dir = useDirectory();
  return useCallback((text: string | null | undefined) => previewText(dir, text), [dir]);
}

/** A turn's ask as a list shows it under its task: its first line, a leading mention of the viewer dropped. */
export function useAskLine(): (ask: string | null | undefined) => string {
  const dir = useDirectory();
  return useCallback((ask: string | null | undefined) => previewText(dir, ask, { asked: true }), [dir]);
}

/** A daemon string with its <@key> tokens as names. */
export function Refs({ text }: { text: string | null | undefined }) {
  const refs = useRefs();
  return text ? <>{refs(text)}</> : null;
}
