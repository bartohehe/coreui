import { describe, expect, it } from 'vitest';
import type { TrafficState } from '../api/types';
import { expectTraced, takeTraced } from './traced';
import { dotColor, dotTarget, flowOf, hints, isBlind } from './traffic';

const ok: TrafficState = {
  problem: '',
  upstreams: ['192.168.1.1'],
  log: { status: 'ok', missing: [] },
  metrics: { status: 'ok', missing: [] },
  upstreamLogged: true,
  rates: { requests: 40.4, cacheHits: 0.25, upstream: 10.2, upstreamMs: 18.4, rcodes: {} },
  minute: { queries: 30, clients: 4, cache: 6, upstream: 9 },
};

describe('flowOf', () => {
  it('prefers metrics and takes the clients from the log', () => {
    expect(flowOf(ok)).toEqual({ total: 40, local: 30, upstream: 10, cache: 0.25, upstreamMs: 18.4, clients: 4 });
  });
  it('counts the log while there are no metrics', () => {
    expect(flowOf({ ...ok, rates: null })).toMatchObject({ total: 30, local: 21, upstream: 9, cache: 0.2, upstreamMs: null });
  });
  it('shows no number it does not have', () => {
    const flow = flowOf({ ...ok, rates: null, log: { status: 'off', missing: ['.:53'] } });
    expect(Object.values(flow).every((v) => v === null)).toBe(true);
  });
  it('is never negative when the cache refreshes entries', () => {
    expect(flowOf({ ...ok, rates: { ...ok.rates!, requests: 1, upstream: 3 } }).local).toBe(0);
  });
});

describe('dots', () => {
  it.each([
    ['NOERROR', 'local', 'local', 'local'],
    ['NOERROR', 'cache', 'local', 'local'],
    ['NOERROR', 'upstream', 'upstream', 'internet'],
    ['NXDOMAIN', 'local', 'nxdomain', 'local'],
    ['NXDOMAIN', 'upstream', 'nxdomain', 'internet'],
    ['SERVFAIL', 'upstream', 'failure', 'internet'],
    ['SERVFAIL', 'local', 'failure', 'coredns'],
    ['REFUSED', 'local', 'failure', 'coredns'],
  ] as const)('%s %s', (rcode, source, color, target) => {
    expect(dotColor({ rcode, source })).toBe(color);
    expect(dotTarget({ rcode, source })).toBe(target);
  });
});

describe('hints', () => {
  it('has none when everything works', () => {
    expect(hints(ok)).toEqual([]);
    expect(isBlind(ok)).toBe(false);
  });
  it('gives one fragment when both plugins are missing', () => {
    const missing = ['home.arpa:53', '.:53'];
    const state: TrafficState = { ...ok, log: { status: 'off', missing }, metrics: { status: 'off', missing } };
    const [hint, ...rest] = hints(state);
    expect(rest).toEqual([]);
    expect(hint!.text).toContain('w blokach home.arpa:53, .:53');
    expect(hint!.fragment).toBe('metadata\nlog . "{common} {/forward/upstream}"\nprometheus :9153');
    expect(isBlind(state)).toBe(true);
  });
  it('names the block that is not covered', () => {
    const [hint] = hints({ ...ok, metrics: { status: 'ok', missing: ['.:53'] } });
    expect(hint!.text).toContain('w bloku .:53');
    expect(hint!.fragment).toBe('prometheus :9153');
  });
  it('explains failures without a fragment', () => {
    const list = hints({ ...ok, log: { status: 'forbidden', missing: [] }, metrics: { status: 'failed', missing: [] } });
    expect(list).toHaveLength(2);
    expect(list.every((h) => h.fragment === undefined)).toBe(true);
  });
  it('says when the source of answers is a guess', () => {
    expect(hints({ ...ok, upstreamLogged: false })[0]!.text).toContain('zgaduje');
  });
});

describe('takeTraced', () => {
  it('matches the traced query once and only for a while', () => {
    expectTraced('Router.home.arpa', 'A', 0);
    expect(takeTraced({ name: 'router.home.arpa', type: 'AAAA' }, 1)).toBe(false);
    expect(takeTraced({ name: 'router.home.arpa', type: 'A' }, 1)).toBe(true);
    expect(takeTraced({ name: 'router.home.arpa', type: 'A' }, 2)).toBe(false);
    expectTraced('a.test', 'A', 0);
    expect(takeTraced({ name: 'a.test', type: 'A' }, 60_000)).toBe(false);
  });
});
