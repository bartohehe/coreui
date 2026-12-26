import { describe, expect, it } from 'vitest';
import type { Endpoint, LoggedQuery, Pod } from '../api/types';
import { age, allSilent, duration, endpointState, filterLog, looksMasked, podState, redundancyNote } from './status';

const pod = (change: Partial<Pod> = {}): Pod => ({
  name: 'a',
  node: 'm920q',
  image: '',
  phase: 'Running',
  reason: '',
  stopping: false,
  ready: true,
  restarts: 0,
  created: '',
  ...change,
});

describe('podState', () => {
  it.each([
    [{}, 'Gotowy', 'ok'],
    [{ stopping: true }, 'Kończy pracę', 'warn'],
    [{ ready: false }, 'Niegotowy', 'warn'],
    [{ ready: false, phase: 'Pending', reason: 'ContainerCreating' }, 'Uruchamia się', 'warn'],
    [{ ready: false, reason: 'CrashLoopBackOff' }, 'Nie działa: CrashLoopBackOff', 'err'],
    [{ ready: false, phase: 'Failed' }, 'Zakończony błędem', 'err'],
  ] as const)('%o', (change, text, tone) => {
    expect(podState(pod(change))).toEqual({ text, tone });
  });
});

it('age shows the two largest units', () => {
  const now = Date.parse('2026-12-26T12:00:00Z');
  expect(age('2026-12-26T11:59:40Z', now)).toBe('poniżej minuty');
  expect(age('2026-12-26T12:05:00Z', now)).toBe('poniżej minuty'); // clocks differ
  expect(age('2026-12-26T11:15:00Z', now)).toBe('45 min');
  expect(age('2026-12-26T09:50:00Z', now)).toBe('2 godz. 10 min');
  expect(age('2026-12-25T12:00:00Z', now)).toBe('1 dzień');
  expect(age('2026-12-24T09:00:00Z', now)).toBe('2 dni 3 godz.');
});

describe('redundancyNote', () => {
  it('warns about one node and about one pod', () => {
    expect(redundancyNote([pod(), pod()])).toContain('Oba pody');
    expect(redundancyNote([pod(), pod(), pod()])).toContain('Wszystkie pody');
    expect(redundancyNote([pod()])).toContain('jeden pod');
    expect(redundancyNote([pod(), pod({ stopping: true })])).toContain('jeden pod');
  });
  it('is silent when the pods are spread or missing', () => {
    expect(redundancyNote([pod(), pod({ node: 'other' })])).toBe('');
    expect(redundancyNote([])).toBe('');
  });
});

describe('endpointState', () => {
  const ready = (...checks: Endpoint['checks']): Endpoint => ({ plugin: 'ready', addr: ':8181', path: '/ready', local: false, checks });
  const good = { pod: 'a', status: 200, detail: '' };
  const bad = { pod: 'b', status: 503, detail: 'kubernetes' };
  const silent = { pod: 'c', status: 0, detail: '' };
  it('sums up the pods', () => {
    expect(endpointState(undefined).text).toBe('brak w Corefile');
    expect(endpointState({ ...ready(), local: true }).text).toBe('tylko wewnątrz poda');
    expect(endpointState(ready(good))).toEqual({ text: 'odpowiada', tone: 'ok', problems: [] });
    expect(endpointState(ready(good, bad, silent))).toEqual({
      text: 'odpowiada 1 z 3',
      tone: 'err',
      problems: ['b: HTTP 503, kubernetes', 'c: nie odpowiada'],
    });
  });
  it('recognizes a missing connection to the pods', () => {
    expect(allSilent([ready(silent), ready(silent)])).toBe(true);
    expect(allSilent([ready(silent), ready(bad)])).toBe(false);
    expect(allSilent([])).toBe(false);
  });
});

describe('filterLog', () => {
  const q = (id: number, name: string, client: string, rcode = 'NOERROR') => ({ id, name, client, rcode }) as LoggedQuery;
  const log = [
    q(1, 'router.home.arpa', '192.168.1.38'),
    q(2, 'example.com', '192.168.1.101'),
    q(3, 'wpad.home.arpa', '192.168.1.38', 'NXDOMAIN'),
  ];
  const devices = { '192.168.1.38': 'm920q.home.arpa' };
  const ids = (name: string, client: string, rcode: string | null) =>
    filterLog(log, { name, client, rcode }, devices).map((x) => x.id);
  it('combines the filters and puts the newest first', () => {
    expect(ids('', '', null)).toEqual([3, 2, 1]);
    expect(ids(' HOME.arpa ', '', null)).toEqual([3, 1]);
    expect(ids('', '.101', null)).toEqual([2]);
    expect(ids('', 'm920', null)).toEqual([3, 1]);
    expect(ids('', 'm920', 'NXDOMAIN')).toEqual([3]);
  });
  it('notices that all queries have one address', () => {
    const same = Array.from({ length: 20 }, (_, i) => q(i, 'a', '10.0.0.1'));
    expect(looksMasked(same)).toBe(true);
    expect(looksMasked(same.slice(1))).toBe(false);
    expect(looksMasked([...same, log[0]!])).toBe(false);
  });
});

it('duration keeps short times readable', () => {
  expect(duration(0)).toBe('< 0,01 ms');
  expect(duration(0.1514)).toBe('0,15 ms');
  expect(duration(23.7)).toBe('24 ms');
});
