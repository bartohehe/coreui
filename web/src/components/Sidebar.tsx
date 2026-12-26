import type { ReactNode } from 'react';
import { useStatus } from '../api/client';
import { useTraffic } from '../api/events';
import type { PanelConfig } from '../api/types';
import { podsReady } from '../lib/plural';
import { navigate, type View } from '../lib/route';
import { useTheme } from '../lib/theme';
import { isBlind } from '../lib/traffic';
import { CorefileIcon, Logo, MoonIcon, RecordsIcon, StatusIcon, SunIcon, TraceIcon } from './icons';
import styles from './Sidebar.module.css';

const VIEWS: { view: View; label: string; icon: ReactNode }[] = [
  { view: 'records', label: 'Rekordy', icon: <RecordsIcon /> },
  { view: 'corefile', label: 'Corefile', icon: <CorefileIcon /> },
  { view: 'trace', label: 'Ścieżka zapytania', icon: <TraceIcon /> },
  { view: 'status', label: 'Stan', icon: <StatusIcon /> },
];

interface Props {
  /** Undefined while loading and when the backend cannot be reached. */
  config: PanelConfig | undefined;
  view: View;
  /** Zone shown in the records view. */
  zone: string | undefined;
  /** Zones that are loaded; one that failed to load has no entry. */
  zones: Map<string, { count: number; pending: boolean }>;
  /** The Corefile has unsaved changes. */
  corefileDirty: boolean;
  /** false while the traffic band is paused. */
  live: boolean;
}

export function Sidebar({ config, view, zone, zones, corefileDirty, live }: Props) {
  const [theme, toggleTheme] = useTheme();

  return (
    <nav aria-label="Panel CoreDNS" className={styles.nav}>
      <div className={styles.brand}>
        <Logo />
        <div className={styles.brandText}>
          <strong>{config?.deployment ?? 'CoreDNS'}</strong>
          {config && <span>{place(config)}</span>}
        </div>
      </div>

      {config && (config.fake || config.readOnly) && (
        <div className={styles.tags}>
          {config.fake && <span className="tag tag-new">dane przykładowe</span>}
          {config.readOnly && <span className="tag tag-warn">tylko do odczytu</span>}
        </div>
      )}

      <div className={styles.group}>
        {VIEWS.map((v) => (
          <button
            key={v.view}
            type="button"
            className={styles.navButton}
            aria-current={v.view === view ? 'page' : undefined}
            onClick={() => navigate(v.view)}
          >
            {v.icon}
            {v.label}
            {v.view === 'corefile' && corefileDirty && <UnsavedDot className={styles.navDot} />}
          </button>
        ))}
      </div>

      {config && (
        <div className={styles.group}>
          <h2>Strefy</h2>
          {config.zones.map((z) => (
            <button
              key={z.name}
              type="button"
              className={styles.zoneButton}
              aria-current={view === 'records' && z.name === zone ? 'page' : undefined}
              onClick={() => navigate('records', z.name)}
            >
              <span className="mono">{z.name}</span>
              {z.missing ? (
                <span className="tag tag-warn">brak pliku</span>
              ) : (
                <span className={styles.count}>
                  {zones.get(z.name)?.pending && <UnsavedDot />}
                  {zones.get(z.name)?.count}
                </span>
              )}
            </button>
          ))}
          {config.zones.length === 0 && <p className={styles.note}>Brak stref w Corefile.</p>}
        </div>
      )}

      <div className={styles.footer}>
        <button type="button" className={styles.navButton} onClick={toggleTheme}>
          {theme === 'dark' ? <SunIcon /> : <MoonIcon />}
          {theme === 'dark' ? 'Jasny motyw' : 'Ciemny motyw'}
        </button>
        <div className={styles.status}>
          <PodSummary />
          <LiveSummary live={live} />
        </div>
      </div>
    </nav>
  );
}

function UnsavedDot({ className }: { className?: string | undefined }) {
  return (
    <span className={className}>
      <span className="sr">niezapisane zmiany</span>
      <span aria-hidden="true" className={styles.dot} style={{ display: 'block', background: 'var(--warn)' }} />
    </span>
  );
}

function place({ cluster, namespace }: PanelConfig): string {
  return cluster ? `Klaster ${cluster}, przestrzeń ${namespace}` : `Przestrzeń ${namespace}`;
}

function PodSummary() {
  const status = useStatus();
  if (status.isPending) return null;

  // On error, ignore data from an earlier poll: it may be out of date.
  const pods = status.isError ? undefined : status.data.pods;
  const ready = pods?.filter((p) => p.ready).length ?? 0;
  const ok = pods !== undefined && pods.length > 0 && ready === pods.length;
  const text = !pods ? 'Stan podów nieznany' : pods.length === 0 ? 'Brak podów CoreDNS' : podsReady(ready, pods.length);
  return (
    <span className={styles.statusLine}>
      <span aria-hidden="true" className={styles.dot} style={{ background: ok ? 'var(--ok)' : 'var(--warn)' }} />
      {text}
    </span>
  );
}

function LiveSummary({ live }: { live: boolean }) {
  const { connection, state } = useTraffic();
  if (connection !== 'lost' && !state) return null;
  const working = connection === 'open' && state !== null && !isBlind(state);
  const text = !working ? 'Brak danych o ruchu' : live ? 'Ruch na żywo' : 'Ruch wstrzymany';
  return (
    <span className={styles.statusLine}>
      <span aria-hidden="true" className={styles.dot} style={{ background: working && live ? 'var(--acc)' : 'var(--faint-2)' }} />
      {text}
    </span>
  );
}
