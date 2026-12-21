import type { QueryClient } from '@tanstack/react-query';
import { ApiError, corefileQuery, putZone, zoneQuery } from '../api/client';
import type { Zone, ZoneRecord } from '../api/types';
import { sameRecords } from '../lib/rows';

/**
 * Saves a zone and updates the cached data.
 *
 * All zones and the Corefile share one ConfigMap, so saving any of them
 * changes the version of the others. After a conflict this reads the zone
 * again: if its records are still the ones the user started from, somebody
 * changed a different key, and saving again with the new version is safe.
 */
export async function saveZone(client: QueryClient, zone: Zone, records: ZoneRecord[]): Promise<Zone> {
  let saved: Zone;
  try {
    saved = await putZone(zone.name, zone.resourceVersion, records);
  } catch (err) {
    if (!(err instanceof ApiError) || err.code !== 'conflict') throw err;
    const fresh = await client.fetchQuery({ ...zoneQuery(zone.name), staleTime: 0 });
    if (!sameRecords(fresh.records, zone.records)) throw err;
    saved = await putZone(zone.name, fresh.resourceVersion, records);
  }
  client.setQueryData(zoneQuery(zone.name).queryKey, saved);
  // The other zones and the Corefile now have a new version as well.
  void client.invalidateQueries({ queryKey: corefileQuery.queryKey });
  void client.invalidateQueries({ queryKey: ['zone'], predicate: (q) => q.queryKey[1] !== zone.name });
  return saved;
}
