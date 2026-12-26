import { queryOptions, useQueries, useQuery } from '@tanstack/react-query';
import type {
  Corefile,
  CorefileAnalysis,
  CorefileProblem,
  Endpoint,
  PanelConfig,
  Problem,
  Status,
  TraceResult,
  Zone,
  ZoneRecord,
} from './types';

interface ErrorBody {
  code?: string;
  message?: string;
  record?: { index: number; problem: Problem };
  corefile?: CorefileProblem;
}

/** An error the backend described, or a failed connection to it. */
export class ApiError extends Error {
  constructor(
    readonly code: string,
    message: string,
    /** Set for code "invalid_record". */
    readonly record?: ErrorBody['record'],
    /** Set for code "invalid_corefile". */
    readonly corefile?: CorefileProblem,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

async function request<T>(path: string, init: RequestInit): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, init);
  } catch (cause) {
    if (init.signal?.aborted) throw cause; // the query was canceled, not failed
    throw new ApiError('unreachable', 'Panel nie odpowiada. Sprawdź, czy backend działa.');
  }
  if (!res.ok) {
    // A proxy in front of the panel may answer with HTML instead of JSON.
    const body = (await res.json().catch(() => null)) as ErrorBody | null;
    throw new ApiError(
      body?.code ?? 'unknown',
      body?.message ?? `Panel zwrócił błąd HTTP ${res.status}.`,
      body?.record,
      body?.corefile,
    );
  }
  return (await res.json()) as T;
}

export function useConfig() {
  return useQuery({
    queryKey: ['config'],
    queryFn: ({ signal }) => request<PanelConfig>('/api/config', { signal }),
  });
}

export function useStatus() {
  return useQuery({
    queryKey: ['status'],
    queryFn: ({ signal }) => request<Status>('/api/status', { signal }),
    refetchInterval: 10_000,
  });
}

export function useEndpoints() {
  return useQuery({
    queryKey: ['endpoints'],
    queryFn: ({ signal }) => request<{ endpoints: Endpoint[] }>('/api/endpoints', { signal }),
    refetchInterval: 10_000,
  });
}

/** Names of the devices in the network, by address. */
export function useDevices() {
  return useQuery({
    queryKey: ['devices'],
    queryFn: ({ signal }) => request<{ names: Record<string, string> }>('/api/devices', { signal }),
    refetchInterval: 60_000,
  });
}

const zonePath = (name: string) => `/api/zones/${encodeURIComponent(name)}`;

export const zoneQuery = (name: string) =>
  queryOptions({
    queryKey: ['zone', name],
    queryFn: ({ signal }) => request<Zone>(zonePath(name), { signal }),
  });

/** Loads every zone: the sidebar shows counts, the map needs all addresses. */
export function useZones(names: string[]) {
  return useQueries({ queries: names.map(zoneQuery) });
}

export function putZone(name: string, resourceVersion: string, records: ZoneRecord[]): Promise<Zone> {
  return send<Zone>('PUT', zonePath(name), { resourceVersion, records });
}

function send<T>(method: string, path: string, body: unknown, signal?: AbortSignal): Promise<T> {
  return request<T>(path, {
    method,
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify(body),
    ...(signal && { signal }),
  });
}

/**
 * The editor knows only \n. Without this, a file with Windows line endings
 * would count as edited as soon as it is opened.
 */
const normalizeText = <T extends { text: string }>(c: T): T => ({ ...c, text: c.text.replace(/\r\n?/g, '\n') });

export const corefileQuery = queryOptions({
  queryKey: ['corefile'],
  queryFn: async ({ signal }) => normalizeText(await request<Corefile>('/api/corefile', { signal })),
});

export interface SavedCorefile extends Corefile {
  /** The running CoreDNS will not notice the change. */
  restartNeeded: boolean;
}

export async function putCorefile(resourceVersion: string, text: string): Promise<SavedCorefile> {
  return normalizeText(await send<SavedCorefile>('PUT', '/api/corefile', { resourceVersion, text }));
}

/** Checks a text that is not saved yet. */
export const analysisQuery = (text: string) =>
  queryOptions({
    queryKey: ['corefile-analysis', text],
    queryFn: ({ signal }) => send<CorefileAnalysis>('POST', '/api/corefile/analysis', { text }, signal),
    // The same text always gives the same result. Every pause in typing adds
    // an entry, so they are dropped soon.
    staleTime: Infinity,
    gcTime: 10_000,
  });

export function restartDeployment(): Promise<unknown> {
  return send('POST', '/api/rollout-restart', {});
}

/** Predicts the path of a query and asks CoreDNS. */
export function traceQuery(name: string, type: string): Promise<TraceResult> {
  return send('POST', '/api/trace', { name, type });
}
