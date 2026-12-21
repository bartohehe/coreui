import { expect, test } from 'vitest';
import type { Subnet } from '../api/types';
import { buildRow, inDHCPPool, shortIP } from './addressMap';

const one = (ip: string, label: string) => ({ from: ip, to: ip, label });

const lan: Subnet = {
  name: 'LAN',
  cidr: '192.168.1.0/24',
  dhcp: { from: '192.168.1.100', to: '192.168.1.199' },
  reserved: [one('192.168.1.1', 'router'), { from: '192.168.1.3', to: '192.168.1.5', label: 'pool' }],
};

test('counts each address of the subnet once', () => {
  const row = buildRow(lan, ['192.168.1.10', '192.168.1.10', '192.168.1.254', '10.0.0.1', '192.168.1.255', 'fd00::1']);
  expect(row.usedCount).toBe(2);
});

test('suggests the first address that is not used, reserved or in the pool', () => {
  expect(buildRow(lan, []).next).toBe('192.168.1.2');
  expect(buildRow(lan, ['192.168.1.2']).next).toBe('192.168.1.6');
  const below = Array.from({ length: 99 }, (_, i) => `192.168.1.${i + 1}`);
  expect(buildRow(lan, below).next).toBe('192.168.1.200');
});

test('suggests nothing when the subnet is full', () => {
  const all = Array.from({ length: 254 }, (_, i) => `192.168.1.${i + 1}`);
  expect(buildRow(lan, all).next).toBeNull();
});

test('places the DHCP pool on the bar', () => {
  // The values of the design reference: left 38.98%, width 39.37%.
  const { dhcp } = buildRow(lan, []);
  expect(dhcp?.left).toBeCloseTo(38.98, 2);
  expect(dhcp?.width).toBeCloseTo(39.37, 2);
});

test('works for networks that are not /24', () => {
  const row = buildRow({ name: 'x', cidr: '10.0.254.0/23', dhcp: null, reserved: [] }, ['10.0.254.2']);
  expect(row.next).toBe('10.0.254.3');
  expect(row.dhcp).toBeNull();
  expect(shortIP('10.0.255.3', row.cidr)).toBe('10.0.255.3');
  expect(shortIP('192.168.1.6', lan.cidr)).toBe('.6');
});

test.each([
  ['192.168.1.99', false],
  ['192.168.1.100', true],
  ['192.168.1.199', true],
  ['192.168.1.200', false],
  ['fd00::1', false],
])('inDHCPPool(%s)', (ip, want) => {
  expect(inDHCPPool(ip, [lan])).toBe(want);
});
