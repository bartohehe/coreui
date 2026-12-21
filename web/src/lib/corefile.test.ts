import { expect, test } from 'vitest';
import { corefileProblemText, imageVersion, zonesText } from './corefile';

test('problems name the line', () => {
  expect(corefileProblemText({ code: 'unknown', line: 4, detail: 'foo' })).toContain('„foo” w linii 4');
  expect(corefileProblemText({ code: 'syntax', line: 0, detail: 'x' })).toBe('Błąd składni. Parser CoreDNS zgłasza: x');
});

test.each([
  [['.'], 'pozostałe nazwy'],
  [['home.arpa'], 'strefa home.arpa'],
  [['a.test', 'b.test'], 'strefy a.test, b.test'],
])('zonesText(%j)', (zones, want) => {
  expect(zonesText(zones)).toBe(want);
});

test.each([
  ['coredns/coredns:1.15.0', '1.15.0'],
  ['registry.k8s.io/coredns/coredns:v1.12.1', '1.12.1'],
  ['localhost:5000/coredns:1.15.0@sha256:abc', '1.15.0'],
  ['coredns/coredns:latest', null],
])('imageVersion(%s)', (image, want) => {
  expect(imageVersion(image)).toBe(want);
});
