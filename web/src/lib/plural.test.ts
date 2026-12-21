import { expect, test } from 'vitest';
import { plural, podsReady } from './plural';

test.each([
  [0, 'rekordów'],
  [1, 'rekord'],
  [2, 'rekordy'],
  [4, 'rekordy'],
  [5, 'rekordów'],
  [12, 'rekordów'],
  [14, 'rekordów'],
  [21, 'rekordów'],
  [22, 'rekordy'],
  [112, 'rekordów'],
])('%i %s', (n, want) => {
  expect(plural(n, 'rekord', 'rekordy', 'rekordów')).toBe(want);
});

test.each([
  [1, 1, '1 z 1 poda gotowy'],
  [0, 1, '0 z 1 poda gotowych'],
  [2, 2, '2 z 2 podów gotowe'],
  [1, 2, '1 z 2 podów gotowy'],
])('podsReady(%i, %i)', (ready, total, want) => {
  expect(podsReady(ready, total)).toBe(want);
});
