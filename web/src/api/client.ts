import { useQuery } from '@tanstack/react-query';
import type { PanelConfig, Status } from './types';

/** An error the backend described, or a failed connection to it. */
export class ApiError extends Error {
  constructor(
    readonly code: string,
    message: string,
  ) {
    super(message);
    this.name = 'ApiError';
  }
}

async function getJSON<T>(path: string, signal: AbortSignal): Promise<T> {
  let res: Response;
  try {
    res = await fetch(path, { signal });
  } catch (cause) {
    if (signal.aborted) throw cause; // the query was canceled, not failed
    throw new ApiError('unreachable', 'Panel nie odpowiada. Sprawdź, czy backend działa.');
  }
  if (!res.ok) {
    // A proxy in front of the panel may answer with HTML instead of JSON.
    const body = (await res.json().catch(() => null)) as { code?: string; message?: string } | null;
    throw new ApiError(body?.code ?? 'unknown', body?.message ?? `Panel zwrócił błąd HTTP ${res.status}.`);
  }
  return (await res.json()) as T;
}

export function useConfig() {
  return useQuery({
    queryKey: ['config'],
    queryFn: ({ signal }) => getJSON<PanelConfig>('/api/config', signal),
  });
}

export function useStatus() {
  return useQuery({
    queryKey: ['status'],
    queryFn: ({ signal }) => getJSON<Status>('/api/status', signal),
    refetchInterval: 10_000,
  });
}
