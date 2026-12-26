import { useEffect, useEffectEvent, useState, type CSSProperties } from 'react';
import { onQueries } from '../api/events';
import type { LoggedQuery } from '../api/types';
import { takeTraced } from '../lib/traced';
import { dotColor, dotTarget } from '../lib/traffic';
import styles from './TrafficBand.module.css';

/** More dots at once would be a blur, not information. */
const MAX_DOTS = 18;
/** The backend sends queries in groups; the dots leave one after another. */
const STAGGER_MS = 80;

const STOP = { coredns: '37.5%', local: '62.5%', internet: '87.5%' };
const DURATION = { coredns: 1000, local: 1500, internet: 2000 };
const TRACED_DURATION = 2600;

interface Dot {
  query: LoggedQuery;
  delay: number;
  traced: boolean;
}

/** Every dot is one query from the log. */
export function Dots({ live }: { live: boolean }) {
  const [dots, setDots] = useState<Dot[]>([]);

  const add = useEffectEvent((queries: LoggedQuery[]) => {
    // A hidden tab does not run animations, so dots would pile up.
    if (!live || document.hidden) return;
    const fresh = queries
      .filter((q) => q.live)
      .map((query, i) => ({ query, delay: i * STAGGER_MS, traced: takeTraced(query) }));
    if (fresh.length === 0) return;
    setDots((now) => {
      // The traced query always gets a dot, the rest while there is room.
      let room = MAX_DOTS - now.length;
      return [...now, ...fresh.filter((d) => d.traced || room-- > 0)];
    });
  });
  useEffect(() => onQueries((queries) => add(queries)), []);

  return dots.map(({ query, delay, traced }) => {
    const target = dotTarget(query);
    return (
      <span
        key={query.id}
        className={traced ? `${styles.dot} ${styles.traced}` : styles.dot}
        data-color={traced ? 'traced' : dotColor(query)}
        data-hollow={query.source === 'cache' && !traced ? '' : undefined}
        style={
          {
            top: query.source === 'upstream' ? 140 : 60,
            '--stop': STOP[target],
            animationDuration: `${traced ? TRACED_DURATION : DURATION[target]}ms`,
            animationDelay: `${delay}ms`,
          } as CSSProperties
        }
        onAnimationEnd={() => setDots((now) => now.filter((d) => d.query.id !== query.id))}
      >
        {traced && <span className={styles.dotLabel}>{query.name}</span>}
      </span>
    );
  });
}
