import { useMutation } from '@tanstack/react-query';
import { useEffect, useEffectEvent, useState, type FormEvent } from 'react';
import { traceQuery } from '../api/client';
import type { PanelConfig, TraceResult, Zone } from '../api/types';
import { corefileProblemText } from '../lib/corefile';
import { navigate, toHash, TRACE_TYPES, type TraceQuery } from '../lib/route';
import { examples } from '../lib/trace';
import { expectTraced } from '../lib/traced';
import styles from './Trace.module.css';
import { TraceAnswer } from './TraceAnswer';
import { TraceRail } from './TraceRail';

interface Props {
  config: PanelConfig;
  zones: Zone[];
  /** Query from the URL, e.g. after "Prześledź" in the records table. */
  query: TraceQuery | null;
  /** Some zone has unsaved changes. */
  pending: boolean;
  onAddRecord: (zone: string, name: string, type: string) => void;
}

export default function TraceView({ config, zones, query, pending, onAddRecord }: Props) {
  const [name, setName] = useState(query?.name ?? '');
  const [type, setType] = useState(query?.type ?? 'A');
  const trace = useMutation({
    mutationFn: (q: TraceQuery) => {
      expectTraced(q.name, q.type); // the band marks its dot
      return traceQuery(q.name, q.type);
    },
  });

  // A link or the back button changes the query in the URL. The form then
  // shows it; React allows setting state during render for this.
  const key = query ? `${query.name} ${query.type}` : '';
  const [shown, setShown] = useState(key);
  if (key !== shown) {
    setShown(key);
    if (query) {
      setName(query.name);
      setType(query.type);
    }
  }
  const start = useEffectEvent((q: TraceQuery) => trace.mutate(q));
  const queryName = query?.name;
  const queryType = query?.type;
  useEffect(() => {
    if (queryName && queryType) start({ name: queryName, type: queryType });
  }, [queryName, queryType]);

  // Running the same query again matters: the second answer may come from
  // the cache. Changing the URL alone would not run it.
  const run = (q: TraceQuery) => {
    const clean = { name: q.name.trim().toLowerCase().replace(/\.$/, ''), type: q.type };
    if (!clean.name) return;
    if (window.location.hash === toHash('trace', clean)) trace.mutate(clean);
    else navigate('trace', clean);
  };
  const submit = (e: FormEvent) => {
    e.preventDefault();
    run({ name, type });
  };

  const result: TraceResult | undefined = trace.data;
  return (
    <div className={styles.view}>
      <header>
        <h1 className={styles.title}>Ścieżka zapytania</h1>
        <p className={styles.subtitle}>
          Sprawdź, który blok serwera i który plugin obsłuży nazwę. Przewidywanie bierze zapisany Corefile i strefy, a
          obok widać, co naprawdę odpowiedział CoreDNS.
        </p>
      </header>

      <form className={styles.form} onSubmit={submit}>
        <label className={`field ${styles.nameField}`}>
          Nazwa
          <input
            className="input mono"
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder={zones[0] ? `np. ${zones[0].name}` : 'np. router.home.arpa'}
            autoComplete="off"
            spellCheck={false}
            required
          />
        </label>
        <label className={`field ${styles.typeField}`}>
          Typ
          <select className="input" value={type} onChange={(e) => setType(e.target.value)}>
            {TRACE_TYPES.map((t) => (
              <option key={t} value={t}>
                {t}
              </option>
            ))}
          </select>
        </label>
        <button type="submit" className="btn btn-primary" disabled={trace.isPending}>
          Prześledź
        </button>
      </form>

      <div className={styles.examples}>
        <span className={styles.examplesLabel}>Spróbuj:</span>
        {examples(zones, config.hosts).map((e) => (
          <button key={`${e.name} ${e.type}`} type="button" className={`mono ${styles.example}`} onClick={() => run(e)}>
            {e.type === 'A' ? e.name : `${e.name} ${e.type}`}
          </button>
        ))}
      </div>

      {pending && (
        <p className="notice">Masz niezapisane zmiany w strefach. Nie są jeszcze widoczne w odpowiedziach.</p>
      )}

      {trace.isPending && (
        <p className={styles.waiting} role="status">
          Sprawdzam {trace.variables?.name} {trace.variables?.type}…
        </p>
      )}
      {trace.isError && (
        <p role="alert" className="error">
          {trace.error.message}
        </p>
      )}
      {result && !trace.isPending && (
        <>
          {result.corefile && (
            <div role="alert" className={`error ${styles.alert}`}>
              <p>
                Zapisany Corefile ma błąd, więc panel nie przewidzi ścieżki. {corefileProblemText(result.corefile)}
              </p>
              <button type="button" className="btn" onClick={() => navigate('corefile')}>
                Otwórz Corefile
              </button>
            </div>
          )}
          <div className={styles.result}>
            {result.analysis && <TraceRail analysis={result.analysis} comparison={result.comparison} />}
            <TraceAnswer
              key={`${trace.submittedAt}`}
              result={result}
              name={trace.variables?.name ?? ''}
              type={trace.variables?.type ?? ''}
              canAdd={!config.readOnly}
              onAddRecord={onAddRecord}
            />
          </div>
        </>
      )}
    </div>
  );
}
