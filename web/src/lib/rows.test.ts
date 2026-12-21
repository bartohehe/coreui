import { expect, test } from 'vitest';
import type { ZoneRecord } from '../api/types';
import { countChanges, sameRecords, sortRows, toRecords, toRows, type Row } from './rows';

const rec = (name: string, value = '192.168.1.1', type: ZoneRecord['type'] = 'A'): ZoneRecord => ({
  name,
  type,
  value,
  ttl: null,
});
const saved = toRows([rec('a'), rec('b'), rec('c')]);

test('rows and records convert back and forth', () => {
  expect(toRecords(saved)).toEqual([rec('a'), rec('b'), rec('c')]);
});

test('countChanges', () => {
  const [a, b, c] = saved as [Row, Row, Row];
  expect(countChanges(saved, saved)).toBe(0);
  expect(countChanges(saved, [a, b])).toBe(1);
  expect(countChanges(saved, [a, { ...b, ttl: 0 }, c, { ...rec('d'), id: 'new' }])).toBe(2);
  // Edited and then edited back is not a change.
  expect(countChanges(saved, [a, { ...b }, c])).toBe(0);
});

test('sameRecords', () => {
  expect(sameRecords([rec('a')], [rec('a')])).toBe(true);
  expect(sameRecords([rec('a')], [rec('a'), rec('b')])).toBe(false);
  expect(sameRecords([rec('a')], [{ ...rec('a'), ttl: 60 }])).toBe(false);
});

test('sortRows puts the zone first and sorts types within a name', () => {
  const rows = toRows([rec('b'), rec('a', 'fd00::1', 'AAAA'), rec('a'), rec('@', 'ns1', 'NS')]);
  expect(sortRows(rows).map((r) => `${r.name} ${r.type}`)).toEqual(['@ NS', 'a A', 'a AAAA', 'b A']);
});
