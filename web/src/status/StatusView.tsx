import { useEndpoints, useStatus } from '../api/client';
import type { Endpoint, PanelConfig, Pod } from '../api/types';
import { age, allSilent, endpointState, podState, redundancyNote } from '../lib/status';
import { QueryLog } from './QueryLog';
import styles from './Status.module.css';

export function StatusView({ config }: { config: PanelConfig }) {
  const status = useStatus();
  const images = new Set(status.data?.pods.map((p) => p.image));
  return (
    <div className={styles.view}>
      <header>
        <h1>Stan</h1>
        <p>
          Wdrożenie <span className="mono">{config.deployment}</span> w przestrzeni nazw{' '}
          <span className="mono">{config.namespace}</span>
          {images.size === 1 && (
            <>
              , obraz <span className="mono">{[...images][0]}</span>
            </>
          )}
        </p>
      </header>
      <div className={styles.row}>
        <section aria-labelledby="pods-h" className={`${styles.card} ${styles.pods}`}>
          <h2 id="pods-h">Pody</h2>
          {status.isError && (
            <p role="alert" className={`error ${styles.cardError}`}>
              {status.error.message}
            </p>
          )}
          {status.data && !status.isError && <Pods pods={status.data.pods} now={status.dataUpdatedAt} />}
        </section>
        <Endpoints />
      </div>
      <QueryLog />
    </div>
  );
}

function Pods({ pods, now }: { pods: Pod[]; now: number }) {
  if (pods.length === 0) return <p className={styles.note}>Wdrożenie nie ma żadnego poda, więc DNS nie działa.</p>;
  const note = redundancyNote(pods);
  return (
    <>
      <div className="tablewrap">
        <table className={styles.table}>
          <thead>
            <tr>
              <th scope="col">Nazwa</th>
              <th scope="col">Stan</th>
              <th scope="col">Węzeł</th>
              <th scope="col">Restarty</th>
              <th scope="col">Wiek</th>
            </tr>
          </thead>
          <tbody>
            {pods.map((p) => {
              const state = podState(p);
              return (
                <tr key={p.name}>
                  <td className="mono">{p.name}</td>
                  <td>
                    <span className={styles.state}>
                      <span aria-hidden="true" className={styles.dot} data-tone={state.tone} />
                      {state.text}
                    </span>
                  </td>
                  <td className="mono">{p.node || 'nieprzydzielony'}</td>
                  <td>{p.restarts}</td>
                  <td>{age(p.created, now)}</td>
                </tr>
              );
            })}
          </tbody>
        </table>
      </div>
      {note && <p className={styles.note}>{note}</p>}
    </>
  );
}

const KNOWN: { plugin: Endpoint['plugin']; text: string }[] = [
  { plugin: 'health', text: 'Zdrowie procesu' },
  { plugin: 'ready', text: 'Gotowość do ruchu' },
  { plugin: 'prometheus', text: 'Metryki Prometheus' },
];

function Endpoints() {
  const { data, isError, error } = useEndpoints();
  // A plugin can have several addresses, or none and then one empty row.
  const rows = KNOWN.flatMap(({ plugin, text }) => {
    const found = data?.endpoints.filter((e) => e.plugin === plugin) ?? [];
    return (found.length > 0 ? found : [undefined]).map((endpoint) => ({ plugin, text, endpoint }));
  });
  return (
    <section aria-labelledby="ep-h" className={`${styles.card} ${styles.endpoints}`}>
      <h2 id="ep-h">Endpointy z Corefile</h2>
      {isError && (
        <p role="alert" className={`error ${styles.cardError}`}>
          {error.message}
        </p>
      )}
      {!data && !isError && <p className={styles.note}>Sprawdzam…</p>}
      {data && !isError && (
        <>
          <ul className={styles.list}>
            {rows.map(({ plugin, text, endpoint }) => {
              const state = endpointState(endpoint);
              return (
                <li key={plugin + (endpoint?.addr ?? '')}>
                  <div className={styles.endpoint}>
                    <span className={styles.what}>
                      <b className="mono">{plugin}</b>
                      <span>{text}</span>
                    </span>
                    <span className={styles.result}>
                      {endpoint && (
                        <span className="mono">
                          {endpoint.addr}
                          {endpoint.path}
                        </span>
                      )}
                      <span data-tone={state.tone}>{state.text}</span>
                    </span>
                  </div>
                  {!allSilent(data.endpoints) &&
                    state.problems.map((p) => (
                      <p key={p} className={styles.problem}>
                        {p}
                      </p>
                    ))}
                </li>
              );
            })}
          </ul>
          {allSilent(data.endpoints) && (
            <p className={styles.note}>
              Żaden pod nie odpowiada pod żadnym adresem. To normalne, gdy panel działa poza klastrem, bo adresy podów są
              dostępne tylko w środku. W klastrze sprawdź NetworkPolicy, a po zmianie Corefile zrestartuj wdrożenie.
            </p>
          )}
        </>
      )}
    </section>
  );
}
