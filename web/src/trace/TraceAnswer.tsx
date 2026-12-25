import type { TraceResult } from '../api/types';
import { differences, digText, formatMs, hint, predictedText, rcodeText } from '../lib/trace';
import styles from './Trace.module.css';

interface Props {
  result: TraceResult;
  name: string;
  type: string;
  /** False in read-only mode. */
  canAdd: boolean;
  onAddRecord: (zone: string, name: string, type: string) => void;
}

const queryErrors = {
  no_server:
    'Na przykładowych danych nie ma prawdziwego CoreDNS, więc widać tylko przewidywanie. Ustaw PANEL_DNS_ADDRESS, np. 192.168.1.241:53, żeby pytać serwer.',
  timeout: 'CoreDNS nie odpowiedział w ciągu 2 s.',
  unreachable: 'Nie udało się wysłać zapytania do CoreDNS.',
};

/** The response: the real one when there is one, else the prediction. */
export function TraceAnswer({ result, name, type, canAdd, onAddRecord }: Props) {
  const { analysis, response, comparison } = result;
  const p = analysis?.prediction;
  const rcode = response?.rcode ?? p?.rcode ?? '';
  const empty = response ? response.answer.length === 0 : (p?.answer.length ?? 0) === 0;
  const by = comparison?.cache === 'hit' ? 'cache' : p?.by || 'żaden plugin';
  const aa = response ? response.flags.includes('aa') : p?.authoritative;
  const diffs = p && comparison ? differences(p, comparison) : [];
  const nxdomain = response ? response.rcode === 'NXDOMAIN' : p?.kind === 'nxdomain';

  return (
    <section aria-live="polite" aria-label="Odpowiedź" className={styles.answer}>
      <div className={styles.rcodeBox}>
        <span className={`mono ${styles.rcode}`} data-rcode={rcode || 'unknown'}>
          {rcode || '?'}
        </span>
        <span className={styles.rcodeText}>
          {rcodeText(rcode, empty)}
          {!response && ' (przewidywanie)'}
        </span>
      </div>
      <dl className={styles.facts}>
        <div>
          <dt>Odpowiedział</dt>
          <dd className="mono">{by}</dd>
        </div>
        <div>
          <dt>Autorytatywna</dt>
          <dd>{aa === undefined ? '?' : aa ? 'tak' : 'nie'}</dd>
        </div>
        {response && (
          <div>
            <dt>Czas</dt>
            <dd>{formatMs(response.milliseconds)}</dd>
          </div>
        )}
        {result.server && (
          <div>
            <dt>Serwer</dt>
            <dd className="mono">{result.server}</dd>
          </div>
        )}
      </dl>

      {comparison && p && (
        <div className={styles.verdict} data-same={comparison.same && comparison.cache !== 'hit'}>
          {comparison.same && comparison.cache !== 'hit' ? (
            <p>Odpowiedź zgadza się z przewidywaniem.</p>
          ) : (
            <ul>
              {diffs.map((d) => (
                <li key={d}>{d}</li>
              ))}
            </ul>
          )}
          {!comparison.same && comparison.cache !== 'hit' && (
            <p className={styles.verdictHint}>
              Zwykle znaczy to, że CoreDNS nie wczytał jeszcze zapisanych zmian: plugin reload sprawdza pliki co 30 s,
              a bez niego potrzebny jest restart wdrożenia.
            </p>
          )}
          {comparison.cache === 'unknown' && (
            <p className={styles.verdictHint}>Nie da się ustalić, czy ta odpowiedź przyszła z cache.</p>
          )}
          {!p.certain && <p className={styles.verdictHint}>Przewidywanie jest niepewne, szczegóły są przy krokach.</p>}
        </div>
      )}

      {result.queryError && <p className={styles.queryError}>{queryErrors[result.queryError]}</p>}

      <pre className={`mono ${styles.dig}`} aria-label={response ? 'Odpowiedź CoreDNS' : 'Przewidywana odpowiedź'}>
        {response ? digText(name, type, response) : p ? predictedText(name, type, p) : ''}
      </pre>

      {analysis && <p className={styles.hint}>{hint(analysis, comparison)}</p>}
      {canAdd && nxdomain && p?.zone && p.rel && (
        <button type="button" className="btn" onClick={() => onAddRecord(p.zone!, p.rel!, type)}>
          Dodaj rekord dla tej nazwy
        </button>
      )}
    </section>
  );
}
