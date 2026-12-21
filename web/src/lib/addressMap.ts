import type { Subnet } from '../api/types';
import { isIPv4 } from './validate';

// Addresses are handled as numbers. IPv4 fits in 32 bits, and plain
// arithmetic (instead of <<) avoids JavaScript's signed 32-bit results.

export function toNumber(ip: string): number {
  return ip.split('.').reduce((n, octet) => n * 256 + Number(octet), 0);
}

function toIP(n: number): string {
  return [n / 2 ** 24, n / 2 ** 16, n / 2 ** 8, n].map((v) => Math.floor(v) % 256).join('.');
}

/** A part of the bar, in percent of its width. */
export interface Span {
  left: number;
  width: number;
}

export interface SubnetRow {
  name: string;
  cidr: string;
  /** How many addresses have a record or a hosts entry. */
  usedCount: number;
  used: Span[];
  reserved: Span[];
  dhcp: Span | null;
  /** First free address outside the DHCP pool, if any. */
  next: string | null;
}

export function buildRow(subnet: Subnet, addresses: string[]): SubnetRow {
  const [base = '', bits = '24'] = subnet.cidr.split('/');
  const network = toNumber(base);
  const size = 2 ** (32 - Number(bits));
  // The first and the last address (network, broadcast) are not usable.
  const first = network + 1;
  const last = network + size - 2;
  const span = (from: number, to: number): Span => ({
    left: ((from - first) / (size - 2)) * 100,
    width: ((to - from + 1) / (size - 2)) * 100,
  });

  const used = new Set(
    addresses
      .filter(isIPv4)
      .map(toNumber)
      .filter((n) => n >= first && n <= last),
  );
  const reserved = subnet.reserved.map((r) => ({ from: toNumber(r.from), to: toNumber(r.to) }));
  const blocked = [...reserved];
  if (subnet.dhcp) blocked.push({ from: toNumber(subnet.dhcp.from), to: toNumber(subnet.dhcp.to) });

  // Starts at the second address: the first one is a router almost
  // everywhere, even if the configuration does not mention it.
  let next: number | null = null;
  for (let n = first + 1; n <= last && next === null; n++) {
    if (!used.has(n) && !blocked.some((b) => n >= b.from && n <= b.to)) next = n;
  }

  return {
    name: subnet.name,
    cidr: subnet.cidr,
    usedCount: used.size,
    used: [...used].sort((a, b) => a - b).map((n) => span(n, n)),
    reserved: reserved.map((r) => span(r.from, r.to)),
    dhcp: subnet.dhcp && span(toNumber(subnet.dhcp.from), toNumber(subnet.dhcp.to)),
    next: next === null ? null : toIP(next),
  };
}

/** Whether the router may hand out this address to some device. */
export function inDHCPPool(ip: string, subnets: Subnet[]): boolean {
  if (!isIPv4(ip)) return false;
  const n = toNumber(ip);
  return subnets.some((s) => s.dhcp && n >= toNumber(s.dhcp.from) && n <= toNumber(s.dhcp.to));
}

/** ".20" in a /24, the whole address in larger networks. */
export function shortIP(ip: string, cidr: string): string {
  return Number(cidr.split('/')[1]) >= 24 ? `.${ip.split('.')[3]}` : ip;
}
