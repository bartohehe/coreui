import type { QueryClient } from '@tanstack/react-query';
import { ApiError, corefileQuery, putCorefile, type SavedCorefile } from '../api/client';
import type { Corefile } from '../api/types';

/**
 * Saves the Corefile and updates the cached data. After a conflict it tries
 * once more if only a zone changed; see saveZone for the reasons.
 */
export async function saveCorefile(client: QueryClient, before: Corefile, text: string): Promise<SavedCorefile> {
  let saved: SavedCorefile;
  try {
    saved = await putCorefile(before.resourceVersion, text);
  } catch (err) {
    if (!(err instanceof ApiError) || err.code !== 'conflict') throw err;
    const fresh = await client.fetchQuery({ ...corefileQuery, staleTime: 0 });
    if (fresh.text !== before.text) throw err;
    saved = await putCorefile(fresh.resourceVersion, text);
  }
  client.setQueryData(corefileQuery.queryKey, saved);
  // Zones may have been added or removed, and all have a new version.
  void client.invalidateQueries({ queryKey: ['config'] });
  void client.invalidateQueries({ queryKey: ['zone'] });
  return saved;
}
