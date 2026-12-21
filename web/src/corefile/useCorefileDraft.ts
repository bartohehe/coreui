import { useState } from 'react';
import type { Corefile } from '../api/types';
import { useUnloadWarning } from '../lib/useUnloadWarning';

export interface CorefileEdits {
  text: string;
  dirty: boolean;
  /** The Corefile was changed elsewhere since the editing started. */
  stale: boolean;
  change: (text: string) => void;
  discard: () => void;
  /** A saved change waits for a restart, because CoreDNS will not notice it. */
  restartNeeded: boolean;
  setRestartNeeded: (needed: boolean) => void;
}

/** Keeps the unsaved Corefile. Like useDrafts, it lives above the views. */
export function useCorefileDraft(saved: Corefile | undefined): CorefileEdits {
  // base is the saved text the changes started from.
  const [draft, setDraft] = useState<{ base: string; text: string } | null>(null);
  const [restartNeeded, setRestartNeeded] = useState(false);
  useUnloadWarning(draft !== null);

  const savedText = saved?.text ?? '';
  return {
    text: draft?.text ?? savedText,
    dirty: draft !== null,
    stale: draft !== null && saved !== undefined && draft.base !== saved.text,
    change: (text) =>
      setDraft((before) => {
        const base = before?.base ?? savedText;
        return text === base ? null : { base, text };
      }),
    discard: () => setDraft(null),
    restartNeeded,
    setRestartNeeded,
  };
}
