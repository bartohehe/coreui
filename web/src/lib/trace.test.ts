import { expect, test } from 'vitest';
import type { Analysis, Comparison, Prediction, Zone } from '../api/types';
import { differences, digText, examples, hint, railSteps, rcodeText } from './trace';

const prediction: Prediction = {
  by: 'file',
  kind: 'answer',
  rcode: 'NOERROR',
  authoritative: true,
  certain: true,
  answer: ['router.home.arpa.\t300\tIN\tA\t192.168.1.1'],
  authority: [],
  additional: [],
  partial: false,
  cache: 300,
  freshTtl: 300,
};

const analysis: Analysis = {
  name: 'router.home.arpa',
  type: 'A',
  block: { label: 'home.arpa:53', zone: 'home.arpa', line: 1 },
  steps: [
    { plugin: 'errors', args: '', line: 3, state: 'pass', reason: 'errors' },
    { plugin: 'cache', args: '300', line: 6, state: 'pass', reason: 'cache', value: '300' },
    { plugin: 'hosts', args: '/etc/coredns/static.hosts', line: 7, state: 'pass', reason: 'hosts_fallthrough' },
    { plugin: 'file', args: '/etc/coredns/db.home.arpa', line: 10, state: 'answer', reason: 'file_answer', value: 'home.arpa' },
  ],
  prediction,
};

const comparison = (c: Partial<Comparison>): Comparison => ({
  same: true,
  rcode: null,
  authoritative: null,
  missing: [],
  extra: [],
  cache: 'miss',
  age: 0,
  ...c,
});

test('the rail follows the prediction', () => {
  const steps = railSteps(analysis, comparison({}));
  expect(steps.map((s) => s.state)).toEqual(['pass', 'pass', 'pass', 'answer']);
  expect(steps[3]).toMatchObject({ label: 'odpowiada autorytatywnie', note: 'Rekord ze strefy home.arpa.' });
  expect(steps[1]!.note).toContain('najwyżej 300 s');
});

test('a cache hit answers at the cache and skips the rest', () => {
  const steps = railSteps(analysis, comparison({ cache: 'hit', age: 88 }));
  expect(steps.map((s) => s.state)).toEqual(['pass', 'answer', 'skip', 'skip']);
  expect(steps[1]).toMatchObject({ label: 'odpowiada z cache' });
  expect(steps[1]!.note).toContain('za 212 s');
  expect(hint(analysis, comparison({ cache: 'hit', age: 88 }))).toMatch(/^Odpowiedź z cache/);
});

test('differences, one sentence each', () => {
  expect(differences(prediction, comparison({}))).toEqual([]);
  expect(
    differences(
      prediction,
      comparison({
        same: false,
        cache: 'hit',
        age: 12,
        rcode: { predicted: 'NOERROR', actual: 'NXDOMAIN' },
        authoritative: { predicted: 'yes', actual: 'no' },
        missing: ['router.home.arpa. IN A 192.168.1.1'],
        extra: ['router.home.arpa. IN A 192.168.1.2'],
      }),
    ),
  ).toEqual([
    'Przewidywanie: file, odpowiedź: z cache (zapamiętana 12 s temu).',
    'Przewidywanie: NOERROR, odpowiedź: NXDOMAIN.',
    'Odpowiedź nie jest autorytatywna, choć przewidywanie mówiło inaczej.',
    'Brak przewidywanego rekordu: router.home.arpa. IN A 192.168.1.1',
    'Rekord spoza przewidywania: router.home.arpa. IN A 192.168.1.2',
  ]);
});

test.each([
  ['NOERROR', false, 'Zapytanie obsłużone'],
  ['NOERROR', true, 'Nazwa istnieje, brak danych'],
  ['NXDOMAIN', true, 'Nazwa nie istnieje'],
  ['', true, 'Odpowiedź zależy od upstreamu'],
  ['BADVERS', true, 'Kod odpowiedzi BADVERS'],
])('rcode %s', (rcode, empty, text) => {
  expect(rcodeText(rcode, empty)).toBe(text);
});

test('hosts before file gets its own hint', () => {
  const hosts = { ...analysis, prediction: { ...prediction, by: 'hosts' } };
  expect(hint(hosts, null)).toMatch(/hosts wykonuje się wcześniej/);
  expect(hint({ ...analysis, block: null, steps: [], prediction: { ...prediction, kind: 'refused' } }, null)).toMatch(
    /Żaden blok/,
  );
});

test('dig layout', () => {
  const text = digText('router.home.arpa', 'A', {
    server: '192.168.1.241:53',
    rcode: 'NOERROR',
    flags: ['qr', 'aa', 'rd'],
    answer: ['router.home.arpa.\t300\tIN\tA\t192.168.1.1'],
    authority: [],
    additional: [],
    milliseconds: 1.25,
    tcp: false,
  });
  expect(text.split('\n')).toEqual([
    ';; status: NOERROR, flags: qr aa rd',
    ';; ANSWER: 1, AUTHORITY: 0, ADDITIONAL: 0',
    '',
    ';; QUESTION SECTION:',
    ';router.home.arpa.              IN  A',
    '',
    ';; ANSWER SECTION:',
    'router.home.arpa.\t300\tIN\tA\t192.168.1.1',
    '',
    ';; Query time: 1,3 ms',
    ';; SERVER: 192.168.1.241:53 (UDP)',
  ]);
});

test('examples come from the zones and hosts', () => {
  const zone = (name: string, records: Zone['records']): Zone => ({
    name,
    records,
    resourceVersion: '1',
    serial: 1,
    nextSerial: 2,
    defaultTTL: 3600,
    preserved: [],
    losses: [],
    shared: false,
  });
  const got = examples(
    [
      zone('home.arpa', [
        { name: '@', type: 'A', value: '192.168.1.2', ttl: null },
        { name: '@', type: 'NS', value: 'ns1', ttl: null },
        { name: 'ns1', type: 'A', value: '192.168.1.241', ttl: null },
        { name: 'router', type: 'A', value: '192.168.1.1', ttl: null },
        { name: 'gw', type: 'CNAME', value: 'router', ttl: null },
        { name: '@', type: 'MX', value: '10 mail', ttl: null },
      ]),
      zone('k8s.home.arpa', [{ name: '*', type: 'A', value: '192.168.1.240', ttl: null }]),
    ],
    [{ names: ['drukarka.home.arpa'] }],
  );
  expect(got).toEqual([
    { name: 'router.home.arpa', type: 'A' },
    { name: 'gw.home.arpa', type: 'A' },
    { name: 'home.arpa', type: 'MX' },
    { name: 'test.k8s.home.arpa', type: 'A' },
    { name: 'drukarka.home.arpa', type: 'A' },
    { name: 'example.com', type: 'AAAA' },
  ]);
});
