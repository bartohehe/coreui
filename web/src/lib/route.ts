import { useSyncExternalStore } from 'react';

export type View = 'records' | 'corefile' | 'trace' | 'status';

export interface Route {
  view: View;
  /** Selected zone in the records view; null means the first one. */
  zone: string | null;
  /** Query of the trace view, from a link or the form. */
  query: TraceQuery | null;
}

export interface TraceQuery {
  name: string;
  type: string;
}

/** Query types the trace view offers, as the backend accepts them. */
export const TRACE_TYPES = ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'NS', 'SOA', 'SRV'];

const PATHS: Record<View, string> = {
  records: 'rekordy',
  corefile: 'corefile',
  trace: 'sciezka',
  status: 'stan',
};

// The view lives in the URL hash, so reload, back and bookmarks work without
// a router and without the server knowing the paths.

export function parseHash(hash: string): Route {
  const [path = '', first, second] = hash.replace(/^#\/?/, '').split('/');
  const view = (Object.keys(PATHS) as View[]).find((v) => PATHS[v] === path) ?? 'records';
  const name = first ? safeDecode(first) : null;
  return {
    view,
    zone: view === 'records' ? name : null,
    query: view === 'trace' && name && second && TRACE_TYPES.includes(second) ? { name, type: second } : null,
  };
}

/** zone selects a zone of the records view, query the trace to show. */
export function toHash(view: View, arg?: string | TraceQuery): string {
  const parts = typeof arg === 'string' ? [arg] : arg ? [arg.name, arg.type] : [];
  return `#/${[PATHS[view], ...parts.map(encodeURIComponent)].join('/')}`;
}

/** decodeURIComponent throws on a malformed escape, e.g. a hand-edited URL. */
function safeDecode(s: string): string | null {
  try {
    return decodeURIComponent(s);
  } catch {
    return null;
  }
}

export function navigate(view: View, arg?: string | TraceQuery): void {
  window.location.hash = toHash(view, arg);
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
