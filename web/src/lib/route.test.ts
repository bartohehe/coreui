import { expect, test } from 'vitest';
import { parseHash, toHash } from './route';

test('round trip', () => {
  expect(parseHash(toHash('records', 'home.arpa'))).toEqual({
    view: 'records',
    zone: 'home.arpa',
    query: null,
  });
  expect(parseHash(toHash('trace'))).toEqual({
    view: 'trace',
    zone: null,
    query: null,
  });
  const query = { name: 'mymind.home.arpa', type: 'AAAA' };
  expect(parseHash(toHash('trace', query))).toEqual({
    view: 'trace',
    zone: null,
    query,
  });
});

test.each(['#/sciezka/a.home.arpa', '#/sciezka/a.home.arpa/ANY', '#/sciezka//A'])('%j has no trace query', (hash) => {
  expect(parseHash(hash).query).toBeNull();
});

test.each(['', '#', '#/', '#/nieznany', '#/rekordy'])('%j opens the records view', (hash) => {
  expect(parseHash(hash)).toEqual({
    view: 'records',
    zone: null,
    query: null,
  });
});

test('malformed zone is ignored', () => {
  expect(parseHash('#/rekordy/%E0%A4%A')).toEqual({
    view: 'records',
    zone: null,
    query: null,
  });
});
