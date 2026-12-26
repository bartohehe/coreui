import { useState } from 'react';
import { useDevices } from '../api/client';
import { useTraffic } from '../api/events';
import type { LoggedQuery, TrafficState } from '../api/types';
import { plural } from '../lib/plural';
import { clockTime, duration, filterLog, looksMasked, type LogFilter } from '../lib/status';
import { dotColor, sourceText } from '../lib/traffic';
import styles from './Status.module.css';

const RCODES = [null, 'NOERROR', 'NXDOMAIN', 'SERVFAIL'];
const NO_FILTER: LogFilter = { name: '', client: '', rcode: null };
const NO_NAMES: Record<string, string> = {};

export function QueryLog() {
  const traffic = useTraffic();
  const devices = useDevices().data?.names ?? NO_NAMES;
  const [filter, setFilter] = useState(NO_FILTER);
  // A copy of the list while it is stopped, so that it can be read in peace.
  const [stopped, setStopped] = useState<LoggedQuery[] | null>(null);

  const queries = stopped ?? traffic.queries;
  const shown = filterLog(queries, filter, devices);
  const empty = queries.length === 0;

  return (
    <section aria-labelledby="log-h" className={styles.log}>
      <div className={styles.logHead}>
        <div>
          <h2 id="log-h">Log zapytań</h2>
          <p>
            {empty
              ? 'Plugin log. Zapytania z widoku Ścieżka zapytania też tu trafiają.'
              : `${shown.length} z ${queries.length} ostatnich zapytań${stopped ? ', lista zatrzymana' : ', najnowsze na górze'}`}
          </p>
        </div>
        {!empty && (
          <button type="button" className="btn btn-on-dark" onClick={() => setStopped(stopped ? null : traffic.queries)}>
            {stopped ? 'Wznów listę' : 'Zatrzymaj listę'}
          </button>
        )}
      </div>

      {empty ? (
        <p className={styles.logEmpty}>{emptyText(traffic.state)}</p>
      ) : (
        <>
          <div className={styles.filters}>
            <label>
              Nazwa
              <input
                className="mono"
                type="search"
                value={filter.name}
                placeholder="np. home.arpa"
                autoComplete="off"
                spellCheck={false}
                onChange={(e) => setFilter({ ...filter, name: e.target.value })}
              />
            </label>
            <label>
              Klient
              <input
                className="mono"
                type="search"
                value={filter.client}
                placeholder="adres lub nazwa"
                autoComplete="off"
                spellCheck={false}
                onChange={(e) => setFilter({ ...filter, client: e.target.value })}
              />
            </label>
            <div role="group" aria-label="Filtruj po kodzie odpowiedzi" className={styles.rcodes}>
              {RCODES.map((r) => (
                <button
                  key={r ?? 'all'}
                  type="button"
                  aria-pressed={filter.rcode === r}
                  onClick={() => setFilter({ ...filter, rcode: r })}
                >
                  {r ?? 'Wszystkie'}
                </button>
              ))}
            </div>
          </div>

          {looksMasked(queries) && (
            <p className={styles.logNote}>
              Wszystkie zapytania mają jeden adres: {queries[0]!.client}. Jeśli pyta więcej urządzeń, Service podmienia ich
              adresy na adres węzła. Pomaga <span className="mono">externalTrafficPolicy: Local</span>.
            </p>
          )}

          {shown.length === 0 ? (
            <p className={styles.logEmpty}>
              Żadne z {queries.length} {plural(queries.length, 'ostatniego zapytania', 'ostatnich zapytań', 'ostatnich zapytań')}{' '}
              nie pasuje do filtrów.{' '}
              <button type="button" className={styles.link} onClick={() => setFilter(NO_FILTER)}>
                Wyczyść filtry
              </button>
            </p>
          ) : (
            // Focusable, so that the keyboard can scroll it.
            <div className={styles.scroll} tabIndex={0} role="region" aria-labelledby="log-h">
              <table>
                <thead>
                  <tr>
                    <th scope="col">Godzina</th>
                    <th scope="col">Klient</th>
                    <th scope="col">Zapytanie</th>
                    <th scope="col">Wynik</th>
                    <th scope="col">Źródło</th>
                    <th scope="col">Czas</th>
                  </tr>
                </thead>
                <tbody>
                  {shown.map((q) => (
                    <tr key={q.id} title={`Pod ${q.pod}`}>
                      <td>{clockTime(q.time)}</td>
                      <td>
                        {q.client}
                        {devices[q.client] && <span className={styles.device}> {devices[q.client]}</span>}
                      </td>
                      <td>
                        {q.name} <span className={styles.device}>{q.type}</span>
                      </td>
                      <td className={styles.rcode} data-color={dotColor(q)}>
                        {q.rcode}
                      </td>
                      <td>{sourceText(q)}</td>
                      <td>{duration(q.milliseconds)}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </>
      )}
    </section>
  );
}

function emptyText(state: TrafficState | null): string {
  switch (state?.log.status) {
    case undefined:
    case 'waiting':
      return 'Czekam na log podów.';
    case 'off':
      return 'W Corefile nie ma pluginu log, więc CoreDNS nie zapisuje zapytań. Potrzebne linie są w pasie „Ruch DNS” u góry.';
    case 'no_pods':
      return 'Nie ma żadnego poda CoreDNS.';
    case 'forbidden':
      return 'Konto panelu nie może czytać logów podów. Dodaj do Role uprawnienie get dla pods/log.';
    case 'failed':
      return 'Panel nie może odczytać logów podów i ponawia próby. Szczegóły są w logu panelu.';
    default:
      return 'Nie było jeszcze żadnego zapytania.';
  }
}
