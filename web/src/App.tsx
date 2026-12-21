import { useConfig } from './api/client';
import type { PanelConfig, ZoneInfo } from './api/types';
import styles from './App.module.css';
import { Sidebar } from './components/Sidebar';
import { useRoute, type View } from './lib/route';

export function App() {
  const route = useRoute();
  const config = useConfig();
  // A zone from an old bookmark may be gone; fall back to the first one.
  const zones = config.data?.zones ?? [];
  const zone = zones.find((z) => z.name === route.zone) ?? zones[0];

  return (
    <div className={styles.app}>
      <Sidebar config={config.data} view={route.view} zone={zone?.name} />
      <main className={styles.main}>
        {config.isError && (
          <div role="alert" className={styles.alert}>
            <p>{config.error.message}</p>
            <button type="button" className="btn" onClick={() => void config.refetch()}>
              Spróbuj ponownie
            </button>
          </div>
        )}
        {config.data?.corefileError && (
          <div role="alert" className={styles.alert}>
            <p>
              Nie udało się odczytać Corefile, więc lista stref jest pusta.{' '}
              <span className="mono">{config.data.corefileError}</span>
            </p>
          </div>
        )}
        {config.data && <ViewContent view={route.view} config={config.data} zone={zone} />}
      </main>
    </div>
  );
}

function ViewContent({ view, config, zone }: { view: View; config: PanelConfig; zone: ZoneInfo | undefined }) {
  switch (view) {
    case 'records':
      if (!zone) {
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
      return (
        <>
          <header>
            <h1 className={`mono ${styles.zoneTitle}`}>
              {zone.name}
              <span>.</span>
            </h1>
            <p className={styles.subtitle}>
              Plik strefy <span className="mono">{zone.file}</span>
            </p>
          </header>
          <Upcoming phase={2} what="Tabela rekordów i mapa adresów" />
        </>
      );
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
