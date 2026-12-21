import { describe, expect, test } from 'vitest';
import shared from '../../../testdata/validation.json';
import type { ZoneRecord } from '../api/types';
import { normalizeName, normalizeValue, validateRecord } from './validate';

describe('cases shared with the backend', () => {
  test.each(shared.cases)('$case', ({ record, problem }) => {
    const got = validateRecord(shared.zone, shared.existing as ZoneRecord[], record as ZoneRecord);
    expect(got ?? '').toBe(problem);
  });
});

test('CNAME next to a record the panel does not edit', () => {
  const record: ZoneRecord = { name: 'x', type: 'CNAME', value: 'y', ttl: null };
  expect(validateRecord('home.arpa', [], record, ['x.home.arpa'])).toBe('other_records');
});

test.each([
  [' NAS ', 'nas'],
  ['nas.home.arpa', 'nas'],
  ['nas.home.arpa.', 'nas'],
  ['home.arpa', '@'],
  ['myhome.arpa', 'myhome.arpa'],
])('normalizeName(%j)', (input, want) => {
  expect(normalizeName(input, 'home.arpa')).toBe(want);
});

test.each([
  ['CNAME', 'gw.home.arpa', 'gw'],
  ['CNAME', 'home.arpa', '@'],
  ['CNAME', 'example.com.', 'example.com.'],
  ['CNAME', 'myhome.arpa', 'myhome.arpa'],
  ['MX', '10   poczta.home.arpa.', '10 poczta'],
  ['TXT', ' "a  b.home.arpa" ', '"a  b.home.arpa"'],
  ['A', ' 192.168.1.1 ', '192.168.1.1'],
] as const)('normalizeValue(%s, %j)', (type, input, want) => {
  expect(normalizeValue(type, input, 'home.arpa')).toBe(want);
});
