import type { Endpoint, LoggedQuery, Pod } from '../api/types';
import { plural } from './plural';

export interface PodState {
  text: string;
  tone: 'ok' | 'warn' | 'err';
}

export function podState(p: Pick<Pod, 'phase' | 'ready' | 'reason' | 'stopping'>): PodState {
  if (p.stopping) return { text: 'Kończy pracę', tone: 'warn' };
  if (p.ready) return { text: 'Gotowy', tone: 'ok' };
  // Kubernetes uses this reason for the normal wait before the start.
  if (p.reason && p.reason !== 'ContainerCreating') return { text: `Nie działa: ${p.reason}`, tone: 'err' };
  if (p.phase === 'Failed') return { text: 'Zakończony błędem', tone: 'err' };
  if (p.phase === 'Pending') return { text: 'Uruchamia się', tone: 'warn' };
  return { text: 'Niegotowy', tone: 'warn' };
}

/** The two largest units, for example "2 dni 3 godz.". */
export function age(created: string, now: number): string {
  const minutes = Math.max(0, Math.floor((now - Date.parse(created)) / 60_000));
  const hours = Math.floor(minutes / 60);
  const days = Math.floor(hours / 24);
  if (days > 0) return `${days} ${plural(days, 'dzień', 'dni', 'dni')}${hours % 24 ? ` ${hours % 24} godz.` : ''}`;
  if (hours > 0) return `${hours} godz.${minutes % 60 ? ` ${minutes % 60} min` : ''}`;
  return minutes > 0 ? `${minutes} min` : 'poniżej minuty';
}

/** What the number of pods and nodes means for failures. */
export function redundancyNote(pods: Pod[]): string {
  const running = pods.filter((p) => !p.stopping);
  if (running.length === 0) return '';
  if (running.length === 1) {
    return 'Działa jeden pod. Przy każdym jego restarcie DNS na chwilę przestaje odpowiadać.';
  }
  const nodes = new Set(running.map((p) => p.node).filter(Boolean));
  if (nodes.size !== 1) return '';
  return running.length === 2
    ? 'Oba pody stoją na jednym węźle. Dwie repliki chronią przed restartem procesu, nie przed awarią węzła.'
    : 'Wszystkie pody stoją na jednym węźle. Repliki chronią przed restartem procesu, nie przed awarią węzła.';
}

export interface EndpointState extends PodState {
  /** One line per pod with a problem. */
  problems: string[];
}

export function endpointState(e: Endpoint | undefined): EndpointState {
  if (!e) return { text: 'brak w Corefile', tone: 'warn', problems: [] };
  if (e.local) return { text: 'tylko wewnątrz poda', tone: 'warn', problems: [] };
  if (e.checks.length === 0) return { text: 'brak podów', tone: 'warn', problems: [] };
  const bad = e.checks.filter((c) => c.status !== 200);
  const problems = bad.map((c) => {
    if (c.status === 0) return `${c.pod}: nie odpowiada`;
    // The body of /ready names the plugins that are not ready.
    return `${c.pod}: HTTP ${c.status}${c.detail && `, ${c.detail}`}`;
  });
  const good = e.checks.length - bad.length;
  if (bad.length === 0) return { text: 'odpowiada', tone: 'ok', problems };
  return { text: good === 0 ? 'nie odpowiada poprawnie' : `odpowiada ${good} z ${e.checks.length}`, tone: 'err', problems };
}

/** No pod answered on any address, so the network is the likely reason. */
export function allSilent(endpoints: Endpoint[]): boolean {
  const checks = endpoints.flatMap((e) => e.checks);
  return checks.length > 0 && checks.every((c) => c.status === 0);
}

export interface LogFilter {
  name: string;
  /** Part of the address or of the device name. */
  client: string;
  rcode: string | null;
}

/** The queries that match, newest first. */
export function filterLog(queries: LoggedQuery[], filter: LogFilter, devices: Record<string, string>): LoggedQuery[] {
  const name = filter.name.trim().toLowerCase();
  const client = filter.client.trim().toLowerCase();
  return queries
    .filter(
      (q) =>
        q.name.toLowerCase().includes(name) &&
        (q.client.includes(client) || (devices[q.client] ?? '').toLowerCase().includes(client)) &&
        (filter.rcode === null || q.rcode === filter.rcode),
    )
    .reverse();
}

const ENOUGH = 20;

/**
 * The Service usually replaces the address of the device with the address
 * of the node. Then every query seems to come from one client.
 */
export function looksMasked(queries: LoggedQuery[]): boolean {
  return queries.length >= ENOUGH && queries.every((q) => q.client === queries[0]!.client);
}

const clock = new Intl.DateTimeFormat('pl-PL', { hour: '2-digit', minute: '2-digit', second: '2-digit' });

export function clockTime(iso: string): string {
  return clock.format(new Date(iso));
}

/** Precise below 10 ms, because the cache answers in microseconds. */
export function duration(ms: number): string {
  if (ms < 0.01) return '< 0,01 ms';
  return `${ms.toFixed(ms < 10 ? 2 : 0).replace('.', ',')} ms`;
}
