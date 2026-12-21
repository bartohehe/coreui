import type { Problem, RecordType, ZoneRecord } from '../api/types';

// The same rules as internal/zone/validate.go. The backend has the last word;
// this copy gives an answer while the form is open. testdata/validation.json
// is run against both.

export const RECORD_TYPES: RecordType[] = ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'SRV', 'NS'];

const LABEL = '[a-z0-9_](?:[a-z0-9_-]*[a-z0-9_])?';
const NAME = new RegExp(`^(?:@|\\*|(?:\\*\\.)?${LABEL}(?:\\.${LABEL})*)$`);
const HOST = `(?:@|\\.|${LABEL}(?:\\.${LABEL})*\\.?)`;
const NUMBER = '\\d{1,5}';
const VALUES: Partial<Record<RecordType, RegExp>> = {
  CNAME: new RegExp(`^${HOST}$`, 'i'),
  NS: new RegExp(`^${HOST}$`, 'i'),
  MX: new RegExp(`^${NUMBER} ${HOST}$`, 'i'),
  SRV: new RegExp(`^${NUMBER} ${NUMBER} ${NUMBER} ${HOST}$`, 'i'),
  TXT: /^"(?:[^"\\]|\\.){0,255}"(?: "(?:[^"\\]|\\.){0,255}")*$/,
};
const MAX_TTL = 2 ** 31 - 1;

export function isIPv4(s: string): boolean {
  const parts = s.split('.');
  return parts.length === 4 && parts.every((p) => /^(0|[1-9]\d{0,2})$/.test(p) && Number(p) <= 255);
}

/** The shortest form of an IPv6 address, or null when s is not one. */
export function canonicalIPv6(s: string): string | null {
  if (!/^[0-9a-f:.]+$/i.test(s) || !s.includes(':')) return null;
  try {
    // The URL parser is the one IPv6 parser browsers have.
    return new URL(`http://[${s}]/`).hostname;
  } catch {
    return null;
  }
}

/** Expands a host name from a zone file: "gw" → "gw.home.arpa." */
export function absoluteName(name: string, zone: string): string {
  if (name === '@') return `${zone}.`;
  return name.endsWith('.') ? name : `${name}.${zone}.`;
}

/** Lets people type the full name where a relative one is expected. */
export function normalizeName(input: string, zone: string): string {
  const name = input.trim().toLowerCase().replace(/\.$/, '');
  if (name === zone) return '@';
  return name.endsWith(`.${zone}`) ? name.slice(0, -zone.length - 1) : name;
}

/**
 * Tidies a value. A target such as "gw.home.arpa" without the final dot would
 * mean gw.home.arpa.home.arpa, which nobody wants, so it becomes "gw".
 */
export function normalizeValue(type: RecordType, input: string, zone: string): string {
  const value = input.trim();
  if (type === 'TXT') return value;
  const words = value.split(/\s+/);
  const last = words.at(-1) ?? '';
  if (type !== 'A' && type !== 'AAAA' && last.toLowerCase().replace(/\.$/, '').endsWith(zone)) {
    const short = normalizeName(last, zone);
    // Unchanged when the ending only looks alike, as in "myhome.arpa".
    if (short !== last.toLowerCase().replace(/\.$/, '')) words[words.length - 1] = short;
  }
  return words.join(' ');
}

/** Checks one record against the others in its zone. null means it is fine. */
export function validateRecord(
  zone: string,
  others: ZoneRecord[],
  record: ZoneRecord,
  /** Absolute names that carry records the panel does not edit. */
  preservedNames: string[] = [],
): Problem | null {
  const { name, type, value, ttl } = record;
  const full = absoluteName(name, zone);
  if (!NAME.test(name) || full.length > 254 || full.split('.').some((l) => l.length > 63)) return 'name';
  if (!RECORD_TYPES.includes(type)) return 'type';
  if (ttl !== null && (ttl < 0 || ttl > MAX_TTL)) return 'ttl';
  if (type === 'CNAME' && name === '@') return 'cname_apex';
  if (!validValue(type, value)) return 'value';

  const same = others.filter((r) => r.name === name);
  const key = compareKey(record, zone);
  if (same.some((r) => r.type === type && compareKey(r, zone) === key)) return 'duplicate';
  if (type === 'CNAME') {
    return same.length > 0 || preservedNames.includes(full.slice(0, -1)) ? 'other_records' : null;
  }
  return same.some((r) => r.type === 'CNAME') ? 'cname_exists' : null;
}

function validValue(type: RecordType, value: string): boolean {
  if (type === 'A') return isIPv4(value);
  if (type === 'AAAA') return canonicalIPv6(value) !== null;
  if (!VALUES[type]?.test(value)) return false;
  if (type === 'TXT') return true;
  const words = value.split(' ');
  const hostLabels = (words.at(-1) ?? '').split('.');
  return words.slice(0, -1).every((n) => Number(n) <= 65535) && hostLabels.every((l) => l.length <= 63);
}

/** Equal for values that mean the same, however they are written. */
function compareKey({ type, value }: ZoneRecord, zone: string): string {
  if (type === 'A' || type === 'TXT') return value;
  if (type === 'AAAA') return canonicalIPv6(value) ?? value;
  const words = value.toLowerCase().split(' ');
  const host = absoluteName(words.pop() ?? '', zone);
  return [...words.map(Number), host].join(' ');
}

/** Explains a problem to the user. */
export function problemText(problem: Problem, record: Pick<ZoneRecord, 'name' | 'type' | 'value'>): string {
  switch (problem) {
    case 'name':
      return record.name === ''
        ? 'Podaj nazwę. Dla wierzchołka strefy wpisz @.'
        : 'Nazwa może zawierać tylko litery, cyfry, myślniki, podkreślniki i kropki. Gwiazdka może stać tylko na początku.';
    case 'type':
      return `Panel nie edytuje rekordów typu ${record.type}.`;
    case 'ttl':
      return 'TTL musi być liczbą od 0 do 2147483647.';
    case 'value':
      return record.value === '' ? 'Podaj wartość rekordu.' : VALUE_HELP[record.type];
    case 'cname_apex':
      return 'CNAME nie może stać na wierzchołku strefy.';
    case 'other_records':
      return `Nazwa ${record.name} ma już inne rekordy. CNAME nie może z nimi współistnieć.`;
    case 'cname_exists':
      return `Nazwa ${record.name} ma już rekord CNAME. Usuń go albo zmień ten rekord na inny typ.`;
    case 'duplicate':
      return 'Taki rekord już istnieje.';
  }
}

const VALUE_HELP: Record<RecordType, string> = {
  A: 'Rekord A wymaga adresu IPv4, np. 192.168.1.20.',
  AAAA: 'Rekord AAAA wymaga adresu IPv6, np. fd00::20.',
  CNAME: 'Rekord CNAME wymaga jednej nazwy, np. router albo example.com.',
  TXT: 'Rekord TXT wymaga tekstu w cudzysłowie, najwyżej 255 znaków na jeden cudzysłów.',
  MX: 'Rekord MX wymaga priorytetu i nazwy serwera, np. 10 poczta.',
  SRV: 'Rekord SRV wymaga priorytetu, wagi, portu i celu, np. 10 5 443 router.',
  NS: 'Rekord NS wymaga nazwy serwera, np. ns1.',
};
