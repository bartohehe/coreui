import { useEffect, useState } from 'react';
import type { Zone, ZoneRecord } from '../api/types';
import { countChanges, sameRecords, toRows, type Row } from '../lib/rows';

/** Unsaved changes to one zone. */
interface Draft {
  /** The saved records the changes started from. */
  base: ZoneRecord[];
  rows: Row[];
}

export interface ZoneEdits {
  saved: Row[];
  rows: Row[];
  /** Number of unsaved changes. */
  pending: number;
  /** The zone was changed elsewhere since the editing started. */
  stale: boolean;
  change: (update: (rows: Row[]) => Row[]) => void;
  discard: () => void;
}

/**
 * Keeps unsaved changes of all zones. It lives above the views, so changes
 * survive switching to another zone or view.
 */
export function useDrafts(): (zone: Zone) => ZoneEdits {
  const [drafts, setDrafts] = useState<Record<string, Draft>>({});

  // Closing the tab would lose the changes, so let the browser ask first.
  const dirty = Object.keys(drafts).length > 0;
  useEffect(() => {
    if (!dirty) return;
    const warn = (e: BeforeUnloadEvent) => e.preventDefault();
    window.addEventListener('beforeunload', warn);
    return () => window.removeEventListener('beforeunload', warn);
  }, [dirty]);

  return (zone) => {
    const draft = drafts[zone.name];
    const saved = toRows(draft?.base ?? zone.records);
    const rows = draft?.rows ?? saved;
    return {
      saved,
      rows,
      pending: draft ? countChanges(saved, rows) : 0,
      stale: draft !== undefined && !sameRecords(draft.base, zone.records),
      change: (update) =>
        setDrafts((all) => {
          const before = all[zone.name];
          const base = before?.base ?? zone.records;
          const next = update(before?.rows ?? toRows(base));
          // Undoing every change by hand also ends the draft.
          if (countChanges(toRows(base), next) === 0) return without(all, zone.name);
          return { ...all, [zone.name]: { base, rows: next } };
        }),
      discard: () => setDrafts((all) => without(all, zone.name)),
    };
  };
}

function without(drafts: Record<string, Draft>, name: string): Record<string, Draft> {
  const rest = { ...drafts };
  delete rest[name];
  return rest;
}
