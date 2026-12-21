import { useSyncExternalStore } from 'react';

export type View = 'records' | 'corefile' | 'trace' | 'status';

export interface Route {
  view: View;
  /** Selected zone in the records view; null means the first one. */
  zone: string | null;
}

const PATHS: Record<View, string> = {
  records: 'rekordy',
  corefile: 'corefile',
  trace: 'sciezka',
  status: 'stan',
};

// The view lives in the URL hash, so reload, back and bookmarks work without
// a router and without the server knowing the paths.

export function parseHash(hash: string): Route {
  const [path = '', zone] = hash.replace(/^#\/?/, '').split('/');
  const view = (Object.keys(PATHS) as View[]).find((v) => PATHS[v] === path) ?? 'records';
  return { view, zone: view === 'records' && zone ? safeDecode(zone) : null };
}

export function toHash(view: View, zone?: string): string {
  return `#/${PATHS[view]}${zone ? `/${encodeURIComponent(zone)}` : ''}`;
}

/** decodeURIComponent throws on a malformed escape, e.g. a hand-edited URL. */
function safeDecode(s: string): string | null {
  try {
    return decodeURIComponent(s);
  } catch {
    return null;
  }
}

export function navigate(view: View, zone?: string): void {
  window.location.hash = toHash(view, zone);
}

function subscribe(onChange: () => void): () => void {
  window.addEventListener('hashchange', onChange);
  return () => window.removeEventListener('hashchange', onChange);
}

export function useRoute(): Route {
  // The snapshot is the hash string: strings compare by value, while a new
  // Route object on every call would make React render forever.
  return parseHash(useSyncExternalStore(subscribe, () => window.location.hash));
}
