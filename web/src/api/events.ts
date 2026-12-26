import { useSyncExternalStore } from 'react';
import type { LoggedQuery, TrafficState } from './types';

/** How many queries the panel keeps, like the backend. */
const KEEP = 200;
const RETRY_MS = 5000;

export interface Traffic {
  connection: 'connecting' | 'open' | 'lost';
  state: TrafficState | null;
  /** Oldest first. */
  queries: LoggedQuery[];
}

/**
 * The live events live outside React. They arrive several times a second,
 * and only the components that show them should render again.
 */
let traffic: Traffic = { connection: 'connecting', state: null, queries: [] };
let source: EventSource | null = null;
let retry: ReturnType<typeof setTimeout> | undefined;
const watchers = new Set<() => void>();
const listeners = new Set<(queries: LoggedQuery[]) => void>();

function update(change: Partial<Traffic>) {
  traffic = { ...traffic, ...change };
  for (const w of watchers) w();
}

function connect() {
  source = new EventSource('/api/events');
  const on = <T>(name: string, handle: (data: T) => void) =>
    source?.addEventListener(name, (e) => handle(JSON.parse((e as MessageEvent<string>).data) as T));

  source.onopen = () => update({ connection: 'open' });
  source.onerror = () => {
    update({ connection: 'lost' });
    // The browser reconnects after a dropped connection, but gives up when
    // the server answers with an error, for example during its restart.
    if (source?.readyState === EventSource.CLOSED) {
      clearTimeout(retry);
      retry = setTimeout(connect, RETRY_MS);
    }
  };
  on<TrafficState>('state', (state) => update({ state }));
  on<LoggedQuery[]>('recent', (queries) => update({ queries }));
  on<LoggedQuery[]>('log', (queries) => {
    update({ queries: [...traffic.queries, ...queries].slice(-KEEP) });
    for (const l of listeners) l(queries);
  });
}

function subscribe(watcher: () => void) {
  if (watchers.size === 0) connect();
  watchers.add(watcher);
  return () => {
    watchers.delete(watcher);
    if (watchers.size > 0) return;
    clearTimeout(retry);
    source?.close();
    source = null;
  };
}

/** The current traffic. The connection is open while a component uses it. */
export function useTraffic(): Traffic {
  return useSyncExternalStore(subscribe, () => traffic);
}

/** Calls back with every group of new queries. Returns the way to stop. */
export function onQueries(listener: (queries: LoggedQuery[]) => void): () => void {
  listeners.add(listener);
  return () => listeners.delete(listener);
}
