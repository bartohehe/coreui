/**
 * Picks the Polish noun form for a count: 1 rekord, 2 rekordy, 5 rekordów,
 * 12 rekordów, 22 rekordy.
 */
export function plural(n: number, one: string, few: string, many: string): string {
  if (n === 1) return one;
  const d = n % 10;
  const h = n % 100;
  return d >= 2 && d <= 4 && (h < 12 || h > 14) ? few : many;
}

/** For example "2 z 2 podów gotowe". */
export function podsReady(ready: number, total: number): string {
  return `${ready} z ${total} ${total === 1 ? 'poda' : 'podów'} ${plural(ready, 'gotowy', 'gotowe', 'gotowych')}`;
}
