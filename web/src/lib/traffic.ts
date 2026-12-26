import type { LoggedQuery, TrafficState } from '../api/types';

/** The numbers in the band. null means there is no data for them. */
export interface Flow {
  total: number | null;
  local: number | null;
  upstream: number | null;
  /** Share of queries answered from the cache, 0 to 1. */
  cache: number | null;
  upstreamMs: number | null;
  /** Different source addresses in the log of the last minute. */
  clients: number | null;
}

/**
 * Metrics count every query, so they come first. The log fills in while
 * they are missing.
 */
export function flowOf(state: TrafficState | null): Flow {
  const flow: Flow = { total: null, local: null, upstream: null, cache: null, upstreamMs: null, clients: null };
  if (!state) return flow;
  const { rates, minute } = state;
  const logged = state.log.status === 'ok';
  if (logged) flow.clients = minute.clients;
  if (rates) {
    flow.total = Math.round(rates.requests);
    flow.upstream = Math.round(rates.upstream);
    flow.cache = rates.cacheHits;
    flow.upstreamMs = rates.upstreamMs;
  } else if (logged) {
    flow.total = minute.queries;
    flow.upstream = minute.upstream;
    flow.cache = minute.queries > 0 ? minute.cache / minute.queries : null;
  }
  if (flow.total !== null && flow.upstream !== null) {
    // The cache may refresh entries on its own, without a query.
    flow.local = Math.max(0, flow.total - flow.upstream);
  }
  return flow;
}

export function percent(share: number): string {
  return `${Math.round(share * 100)}%`;
}

export function milliseconds(ms: number): string {
  return ms < 1 ? 'poniżej 1 ms' : `${Math.round(ms)} ms`;
}

export type DotColor = 'local' | 'upstream' | 'nxdomain' | 'failure';

export function dotColor(q: Pick<LoggedQuery, 'rcode' | 'source'>): DotColor {
  if (q.rcode === 'NXDOMAIN') return 'nxdomain';
  if (q.rcode !== 'NOERROR') return 'failure';
  return q.source === 'upstream' ? 'upstream' : 'local';
}

/** The end of a dot's way, as the name of a node in the band. */
export function dotTarget(q: Pick<LoggedQuery, 'rcode' | 'source'>): 'coredns' | 'local' | 'internet' {
  if (q.source === 'upstream') return 'internet';
  // A failure CoreDNS made itself is no answer from a zone.
  return dotColor(q) === 'failure' ? 'coredns' : 'local';
}

const SOURCE_TEXT = { local: 'lokalnie', cache: 'z cache', upstream: 'przez upstream' };

export function sourceText(q: Pick<LoggedQuery, 'source' | 'guessed'>): string {
  return (q.guessed ? 'prawdopodobnie ' : '') + SOURCE_TEXT[q.source];
}

export interface Hint {
  text: string;
  /** Lines to add to the Corefile, if that solves it. */
  fragment?: string;
}

const LOG_LINES = 'metadata\nlog . "{common} {/forward/upstream}"';
const METRICS_LINE = 'prometheus :9153';

function where(blocks: string[]): string {
  if (blocks.length === 0) return 'w każdym bloku serwera';
  return `w ${blocks.length === 1 ? 'bloku' : 'blokach'} ${blocks.join(', ')}`;
}

/** What is missing for complete data and what to do about it. */
export function hints(state: TrafficState): Hint[] {
  if (state.problem === 'cluster') {
    return [{ text: 'Klaster nie odpowiada, więc dane o ruchu mogą być nieaktualne. Szczegóły są w logu panelu.' }];
  }
  const { log, metrics } = state;
  if (log.status === 'no_pods') return [{ text: 'Nie ma żadnego poda CoreDNS, więc nie ma też ruchu.' }];

  const noLog = log.status === 'off' || (log.status === 'ok' && log.missing.length > 0);
  const noMetrics = metrics.status === 'off' || (metrics.status === 'ok' && metrics.missing.length > 0);
  const out: Hint[] = [];

  if (noLog && noMetrics && log.missing.join() === metrics.missing.join()) {
    out.push({
      text: `${isBlind(state) ? 'Panel nie widzi zapytań' : 'Panel nie widzi wszystkich zapytań'}, bo w Corefile brakuje pluginów log i prometheus. Dopisz ${where(log.missing)} te linie:`,
      fragment: `${LOG_LINES}\n${METRICS_LINE}`,
    });
  } else {
    if (noLog) {
      out.push({
        text: `Pojedynczych zapytań nie widać, bo w Corefile brakuje pluginu log. Dopisz ${where(log.missing)} te linie:`,
        fragment: LOG_LINES,
      });
    }
    if (noMetrics) {
      out.push({
        text: `Metryki nie liczą wszystkich zapytań, bo w Corefile brakuje pluginu prometheus. Dopisz ${where(metrics.missing)} tę linię:`,
        fragment: METRICS_LINE,
      });
    }
  }
  if (metrics.status === 'local') {
    out.push({
      text: 'Plugin prometheus słucha tylko wewnątrz poda (localhost:9153), więc panel nie odczyta metryk. Podaj sam port:',
      fragment: METRICS_LINE,
    });
  }
  if (metrics.status === 'failed') {
    out.push({
      text: 'Panel nie może pobrać metryk z podów. To normalne, gdy działa poza klastrem, bo adresy podów są dostępne tylko w środku. W klastrze sprawdź NetworkPolicy, a po zmianie Corefile zrestartuj wdrożenie.',
    });
  }
  if (log.status === 'forbidden') {
    out.push({ text: 'Konto panelu nie może czytać logów podów. Dodaj do Role uprawnienie get dla pods/log.' });
  }
  if (log.status === 'failed') {
    out.push({ text: 'Panel nie może odczytać logów podów i ponawia próby. Szczegóły są w logu panelu.' });
  }
  if (log.status === 'ok' && !noLog && !state.upstreamLogged) {
    out.push({
      text: 'Log nie mówi, które zapytania poszły do upstreamu, więc panel zgaduje to po czasie odpowiedzi. Żeby mieć pewność, zmień log w blokach z pluginem forward:',
      fragment: LOG_LINES,
    });
  }
  return out;
}

/** true when neither the log nor the metrics give anything to show. */
export function isBlind(state: TrafficState): boolean {
  const none = (s: string) => s !== 'ok' && s !== 'waiting';
  return none(state.log.status) && none(state.metrics.status);
}
