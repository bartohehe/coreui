import { useQuery } from '@tanstack/react-query';
import { lazy, Suspense, useState } from 'react';
import { corefileQuery, useConfig, useZones } from './api/client';
import type { PanelConfig, RecordType, ZoneRecord } from './api/types';
import styles from './App.module.css';
import { TrafficBand } from './band/TrafficBand';
import { ArgoCDNotice } from './components/ArgoCDNotice';
import { Sidebar } from './components/Sidebar';
import { useToast } from './components/Toast';
import { useCorefileDraft } from './corefile/useCorefileDraft';
import { corefileProblemText } from './lib/corefile';
import { navigate, useRoute, type View } from './lib/route';
import { RecordsView } from './records/RecordsView';
import { useDrafts } from './records/useDrafts';
import TraceView from './trace/TraceView';

// CodeMirror is larger than the rest of the panel, so it loads on demand.
const CorefileView = lazy(() => import('./corefile/CorefileView'));

export function App() {
  const route = useRoute();
  const config = useConfig();
  const zoneInfos = config.data?.zones ?? [];
  const zoneQueries = useZones(zoneInfos.map((z) => z.name));
  const editsOf = useDrafts();
  const corefile = useQuery(corefileQuery);
  const corefileEdits = useCorefileDraft(corefile.data);
  const [mapOpen, setMapOpen] = useState(true);
  const [live, setLive] = useState(true);
  const [bandOpen, setBandOpen] = useState(true);
  // "Dodaj rekord dla tej nazwy" in the trace view opens the form in a zone.
  const [preset, setPreset] = useState<{ zone: string; record: Partial<ZoneRecord> } | null>(null);

  const zones = zoneInfos.map((info, i) => {
    const query = zoneQueries[i]!;
    return { info, query, edits: query.data && editsOf(query.data) };
  });
  // A zone from an old bookmark may be gone; fall back to the first one.
  const current = zones.find((z) => z.info.name === route.zone) ?? zones[0];

  // The bar with unsaved changes takes the place where messages appear.
  const [showToast, toast] = useToast(route.view === 'records' && (current?.edits?.pending ?? 0) > 0);

  // Unsaved records count too, so the map never suggests an address twice.
  const addresses = [
    ...zones.flatMap((z) => (z.edits?.rows ?? []).filter((r) => r.type === 'A').map((r) => r.value)),
    ...(config.data?.hosts ?? []).map((h) => h.ip),
  ];
  const summaries = new Map(
    zones.flatMap((z) => (z.edits ? [[z.info.name, { count: z.edits.rows.length, pending: z.edits.pending > 0 }]] : [])),
  );

  const records = () => {
    if (!config.data) return null;
    if (!current) {
      return (
        <>
          <h1 className={styles.title}>Rekordy</h1>
          <div className={styles.panel}>
            <p>
              Panel nie widzi żadnej strefy. Rekordy pojawią się, gdy w Corefile będzie blok z pluginem{' '}
              <span className="mono">file</span>.
            </p>
          </div>
        </>
      );
    }
    const { info, query, edits } = current;
    return (
      <>
        <ArgoCDNotice config={config.data} />
        {query.isError && <LoadError message={query.error.message} onRetry={() => void query.refetch()} />}
        {query.data && edits && (
          <RecordsView
            key={info.name}
            config={config.data}
            info={info}
            zone={query.data}
            edits={edits}
            addresses={addresses}
            mapOpen={mapOpen}
            onToggleMap={() => setMapOpen(!mapOpen)}
            onToast={showToast}
            preset={preset?.zone === info.name ? preset.record : undefined}
            onPresetUsed={() => setPreset(null)}
          />
        )}
      </>
    );
  };

  const addRecord = (zone: string, name: string, type: string) => {
    const editable: string[] = ['A', 'AAAA', 'CNAME', 'TXT', 'MX', 'SRV', 'NS'];
    setPreset({ zone, record: { name, type: (editable.includes(type) ? type : 'A') as RecordType } });
    navigate('records', zone);
  };

  const content = () => {
    if (!config.data) return null;
    switch (route.view) {
      case 'records':
        return records();
      case 'corefile':
        return (
          <>
            {corefile.isError && (
              <LoadError message={corefile.error.message} onRetry={() => void corefile.refetch()} />
            )}
            {corefile.data && (
              <Suspense fallback={null}>
                <CorefileView config={config.data} corefile={corefile.data} edits={corefileEdits} onToast={showToast} />
              </Suspense>
            )}
          </>
        );
      case 'trace':
        return (
          <TraceView
            config={config.data}
            zones={zones.flatMap((z) => (z.query.data ? [z.query.data] : []))}
            query={route.query}
            pending={zones.some((z) => (z.edits?.pending ?? 0) > 0)}
            onAddRecord={addRecord}
          />
        );
      default:
        return <OtherView view={route.view} config={config.data} />;
    }
  };

  return (
    <div className={styles.app}>
      <Sidebar config={config.data} view={route.view} zone={current?.info.name} zones={summaries} corefileDirty={corefileEdits.dirty} live={live} />
      <main className={styles.main}>
        {config.data && (
          <TrafficBand
            config={config.data}
            live={live}
            onToggleLive={() => setLive(!live)}
            open={bandOpen}
            onToggleOpen={() => setBandOpen(!bandOpen)}
          />
        )}
        {config.isError && <LoadError message={config.error.message} onRetry={() => void config.refetch()} />}
        {config.data?.corefileProblem && route.view !== 'corefile' && (
          <div role="alert" className={`error ${styles.loadError}`}>
            <p>
              Nie udało się odczytać Corefile, więc lista stref jest pusta.{' '}
              {corefileProblemText(config.data.corefileProblem)}
            </p>
            <button type="button" className="btn" onClick={() => navigate('corefile')}>
              Otwórz Corefile
            </button>
          </div>
        )}
        {content()}
        {toast}
      </main>
    </div>
  );
}

function LoadError({ message, onRetry }: { message: string; onRetry: () => void }) {
  return (
    <div role="alert" className={`error ${styles.loadError}`}>
      <p>{message}</p>
      <button type="button" className="btn" onClick={onRetry}>
        Spróbuj ponownie
      </button>
    </div>
  );
}

function OtherView({ view, config }: { view: Exclude<View, 'records' | 'corefile' | 'trace'>; config: PanelConfig }) {
  switch (view) {
    case 'status':
      return (
        <>
          <header>
            <h1 className={styles.title}>Stan</h1>
            <p className={styles.subtitle}>
              Wdrożenie <span className="mono">{config.deployment}</span> w przestrzeni nazw{' '}
              <span className="mono">{config.namespace}</span>
            </p>
          </header>
          <Upcoming phase={6} what="Lista podów, endpointy i log zapytań" />
        </>
      );
  }
}

/** Placeholder until the phase that builds the view. */
function Upcoming({ phase, what }: { phase: number; what: string }) {
  return (
    <div className={styles.panel}>
      <p>
        {what}: powstanie w fazie {phase}.
      </p>
    </div>
  );
}
