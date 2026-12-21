import { queryOptions, useQueries, useQuery } from '@tanstack/react-query';
import type { PanelConfig, Problem, Status, Zone, ZoneRecord } from './types';

interface ErrorBody {
  code?: string;
  message?: string;
  record?: { index: number; problem: Problem };
}

/** An error the backend described, or a failed connection to it. */
export class ApiError extends Error {
  constructor(
    readonly code: string,
    message: string,
    /** Set for code "invalid_record". */
    readonly record?: ErrorBody['record'],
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
  return request<Zone>(zonePath(name), {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ resourceVersion, records }),
  });
}
