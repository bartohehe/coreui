import type { LoggedQuery } from '../api/types';

/**
 * The query the trace view sent last. The band marks its dot, so that it
 * can be followed among the others.
 */
let expected: { name: string; type: string; until: number } | null = null;

const PATIENCE_MS = 10_000;

export function expectTraced(name: string, type: string, now = Date.now()): void {
  expected = { name: name.toLowerCase(), type, until: now + PATIENCE_MS };
}

/** true once for the log line of the traced query. */
export function takeTraced(q: Pick<LoggedQuery, 'name' | 'type'>, now = Date.now()): boolean {
  if (!expected || now > expected.until || q.type !== expected.type || q.name.toLowerCase() !== expected.name) return false;
  expected = null;
  return true;
}
