import type { CSSProperties } from 'react';
import type { Analysis, Comparison } from '../api/types';
import { blockNote, railSteps } from '../lib/trace';
import styles from './Trace.module.css';

interface Props {
  analysis: Analysis;
  comparison: Comparison | null;
}

/** The chain as a rail: solid up to the plugin that answers, dashed after it. */
export function TraceRail({ analysis, comparison }: Props) {
  const steps = railSteps(analysis, comparison);
  const answerAt = steps.findIndex((s) => s.state === 'answer' || s.state === 'error');
  return (
    <ol aria-label="Kolejne kroki obsługi zapytania" className={styles.rail}>
      <li className={styles.step}>
        <span aria-hidden="true" className={styles.track}>
          <span className={styles.blockMark} />
          <span className={styles.line} data-reached={analysis.block ? 'true' : 'false'} />
        </span>
        <span className={styles.stepBody}>
          <span className={styles.stepHead}>
            <span className={styles.stepTitle}>Blok</span>
            <span className={`mono ${styles.stepName}`}>{analysis.block?.label ?? 'brak'}</span>
          </span>
          <span className={styles.note}>
            {analysis.block
              ? blockNote(analysis)
              : `Żaden blok nie obsługuje nazwy ${analysis.name}, więc CoreDNS odpowie REFUSED.`}
          </span>
        </span>
      </li>
      {steps.map((s, i) => {
        const last = i === steps.length - 1;
        const reached = answerAt < 0 || i < answerAt;
        return (
          <li
            key={`${s.plugin} ${i}`}
            className={styles.step}
            data-state={s.state}
            style={{ animationDelay: `${(i + 1) * 110}ms` } as CSSProperties}
          >
            <span aria-hidden="true" className={styles.track}>
              <span className={styles.dot} />
              {!last && <span className={styles.line} data-reached={reached ? 'true' : 'false'} />}
            </span>
            <span className={styles.stepBody}>
              <span className={styles.stepHead}>
                <span className={`mono ${styles.stepName}`}>{s.plugin}</span>
                {s.args && <span className={`mono ${styles.args}`}>{s.args}</span>}
                <span className={styles.label}>{s.label}</span>
              </span>
              {s.note && <span className={styles.note}>{s.note}</span>}
            </span>
          </li>
        );
      })}
    </ol>
  );
}
