import { useState } from 'react';
import { useConfig, useZones } from './api/client';
import type { PanelConfig } from './api/types';
import styles from './App.module.css';
import { Sidebar } from './components/Sidebar';
import { useToast } from './components/Toast';
import { useRoute, type View } from './lib/route';
import { RecordsView } from './records/RecordsView';
import { useDrafts } from './records/useDrafts';

export function App() {
  const route = useRoute();
  const config = useConfig();
  const zoneInfos = config.data?.zones ?? [];
  const zoneQueries = useZones(zoneInfos.map((z) => z.name));
  const editsOf = useDrafts();
  const [mapOpen, setMapOpen] = useState(true);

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
          />
        )}
      </>
    );
  };

  return (
    <div className={styles.app}>
      <Sidebar config={config.data} view={route.view} zone={current?.info.name} zones={summaries} />
      <main className={styles.main}>
        {config.isError && <LoadError message={config.error.message} onRetry={() => void config.refetch()} />}
        {config.data?.corefileError && (
          <p role="alert" className="error">
            Nie udało się odczytać Corefile, więc lista stref jest pusta.{' '}
            <span className="mono">{config.data.corefileError}</span>
          </p>
        )}
        {config.data && (route.view === 'records' ? records() : <OtherView view={route.view} config={config.data} />)}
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

function OtherView({ view, config }: { view: Exclude<View, 'records'>; config: PanelConfig }) {
  switch (view) {
    case 'corefile':
      return (
        <>
          <header>
            <h1 className={styles.title}>Corefile</h1>
            <p className={styles.subtitle}>
              ConfigMap{' '}
              <span className="mono">
                {config.namespace}/{config.configMap}
              </span>
              , klucz <span className="mono">Corefile</span>
            </p>
          </header>
          <Upcoming phase={3} what="Edytor i kolejność wykonania pluginów" />
        </>
      );
    case 'trace':
      return (
        <>
          <header>
            <h1 className={styles.title}>Ścieżka zapytania</h1>
            <p className={styles.subtitle}>Sprawdź, który blok serwera i który plugin obsłuży nazwę.</p>
          </header>
          <Upcoming phase={4} what="Analiza i prawdziwe zapytanie" />
        </>
      );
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
