import { expect, test } from 'vitest';
import { parseHash, toHash } from './route';

test('round trip', () => {
  expect(parseHash(toHash('records', 'home.arpa'))).toEqual({ view: 'records', zone: 'home.arpa' });
  expect(parseHash(toHash('trace'))).toEqual({ view: 'trace', zone: null });
});

test.each(['', '#', '#/', '#/nieznany', '#/rekordy'])('%j opens the records view', (hash) => {
  expect(parseHash(hash)).toEqual({ view: 'records', zone: null });
});

test('malformed zone is ignored', () => {
  expect(parseHash('#/rekordy/%E0%A4%A')).toEqual({ view: 'records', zone: null });
});
