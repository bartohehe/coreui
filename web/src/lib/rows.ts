import type { RecordType, ZoneRecord } from '../api/types';

/** A record in the table. The id survives edits, so changes can be tracked. */
export interface Row extends ZoneRecord {
  id: string;
}

export function toRows(records: ZoneRecord[]): Row[] {
  return records.map((r, i) => ({ ...r, id: `saved-${i}` }));
}

export function toRecords(rows: Row[]): ZoneRecord[] {
  return rows.map(({ name, type, value, ttl }) => ({ name, type, value, ttl }));
}

export function sameRecord(a: ZoneRecord, b: ZoneRecord): boolean {
  return a.name === b.name && a.type === b.type && a.value === b.value && a.ttl === b.ttl;
}

export function sameRecords(a: ZoneRecord[], b: ZoneRecord[]): boolean {
  return a.length === b.length && a.every((r, i) => sameRecord(r, b[i]!));
}

export type Change = 'new' | 'edited' | null;

/** How a row differs from what is saved. */
export function changeOf(row: Row, saved: Map<string, Row>): Change {
  const before = saved.get(row.id);
  if (!before) return 'new';
  return sameRecord(before, row) ? null : 'edited';
}

/** Number of added, edited and removed records. */
export function countChanges(saved: Row[], rows: Row[]): number {
  const before = new Map(saved.map((r) => [r.id, r]));
  const ids = new Set(rows.map((r) => r.id));
  return rows.filter((r) => changeOf(r, before)).length + saved.filter((r) => !ids.has(r.id)).length;
}

const TYPE_ORDER: RecordType[] = ['NS', 'A', 'AAAA', 'CNAME', 'MX', 'TXT', 'SRV'];

/** The zone itself first, then by name, then by type. */
export function sortRows(rows: Row[]): Row[] {
  return rows.toSorted((a, b) => {
    if (a.name === b.name) return TYPE_ORDER.indexOf(a.type) - TYPE_ORDER.indexOf(b.type);
    if (a.name === '@') return -1;
    if (b.name === '@') return 1;
    return a.name.localeCompare(b.name);
  });
}
