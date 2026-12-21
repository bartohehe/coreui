import { useStatus } from '../api/client';
import type { CorefileAnalysis, Step } from '../api/types';
import { imageVersion, PLUGIN_NOTES, zonesText } from '../lib/corefile';
import styles from './Corefile.module.css';

export function ExecutionOrder({ analysis }: { analysis: CorefileAnalysis }) {
  const status = useStatus();
  const running = imageVersion(status.data?.pods[0]?.image ?? '');

  return (
    <section aria-labelledby="chain-h" className={styles.order}>
      <div>
        <h2 id="chain-h">Kolejność wykonania</h2>
        <p>
          CoreDNS uruchamia pluginy w kolejności ustalonej przy kompilacji (plugin.cfg). Kolejność wpisów w bloku nie ma
          znaczenia.
        </p>
        {running && running !== analysis.pluginsVersion && (
          <p className={styles.versionNote}>
            Lista pochodzi z CoreDNS {analysis.pluginsVersion}, a w klastrze działa {running}, więc kolejność może się
            różnić.
          </p>
        )}
      </div>

      {analysis.blocks.length === 0 && (
        <p className={styles.noOrder}>Kolejność pojawi się, gdy Corefile da się odczytać.</p>
      )}

      {analysis.blocks.map((b, i) => (
        <div key={i} className={styles.block}>
          <div className={styles.blockHead}>
            <span className="mono">{b.label}</span>
            <span>{zonesText(b.zones)}</span>
          </div>
          <ol>
            {b.chain.map((step, n) => (
              <StepRow key={n} step={step} number={n + 1} />
            ))}
          </ol>
        </div>
      ))}
    </section>
  );
}

function StepRow({ step, number }: { step: Step; number: number }) {
  const color = !step.known ? 'var(--err)' : step.supporting ? 'var(--muted)' : 'var(--ink)';
  return (
    <li>
      <span className={styles.number}>{number}</span>
      <span className="mono" style={{ fontWeight: 600, color }}>
        {step.name}
      </span>
      {step.args && <span className={`mono ${styles.args}`}>{step.args}</span>}
      {step.supporting && <span className={styles.note}>{PLUGIN_NOTES[step.name]}</span>}
      {step.moved && <span className="tag tag-warn">w pliku niżej, linia {step.line}</span>}
      {!step.known && <span className="tag tag-err">nieznany plugin</span>}
    </li>
  );
}
