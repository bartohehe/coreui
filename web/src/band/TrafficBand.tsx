import { useState, type ReactNode } from 'react';
import { useTraffic, type Traffic } from '../api/events';
import type { PanelConfig } from '../api/types';
import { plural } from '../lib/plural';
import { navigate } from '../lib/route';
import { dotColor, flowOf, hints, isBlind, milliseconds, percent, sourceText, type Flow, type Hint } from '../lib/traffic';
import { Dots } from './Dots';
import styles from './TrafficBand.module.css';

interface Props {
  config: PanelConfig;
  /** false stops the dots. The numbers go on. */
  live: boolean;
  onToggleLive: () => void;
  open: boolean;
  onToggleOpen: () => void;
}

export function TrafficBand({ config, live, onToggleLive, open, onToggleOpen }: Props) {
  const traffic = useTraffic();
  const { connection, state } = traffic;
  const flow = flowOf(state);
  const blind = state !== null && isBlind(state);
  const running = live && connection === 'open' && !blind;
  const problems = state ? hints(state) : [];

  return (
    <section aria-labelledby="band-h" className={styles.band}>
      <div className={styles.head}>
        <div className={styles.titleRow}>
          <h2 id="band-h">Ruch DNS</h2>
          <span className={styles.summary}>
            <span aria-hidden="true" className={running ? `${styles.liveDot} ${styles.pulse}` : styles.liveDot} />
            {summary(traffic, flow, live, blind)}
          </span>
        </div>
        <div className={styles.buttons}>
          {!blind && (
            <button type="button" className={styles.button} onClick={onToggleLive}>
              {live ? 'Wstrzymaj' : 'Wznów'}
            </button>
          )}
          <button type="button" className={styles.button} aria-expanded={open} onClick={onToggleOpen}>
            {open ? 'Zwiń' : 'Rozwiń'}
          </button>
        </div>
      </div>

      {open && (
        <>
          {!blind && <Diagram config={config} traffic={traffic} flow={flow} live={live} />}
          {!blind && <Legend />}
          {problems.map((h) => (
            <HintBox key={h.text} hint={h} />
          ))}
        </>
      )}
    </section>
  );
}

function summary({ connection, state }: Traffic, flow: Flow, live: boolean, blind: boolean): string {
  if (connection === 'lost') return 'Brak połączenia z panelem, ponawiam';
  if (!state) return 'Łączę z panelem';
  if (blind) return 'Brak danych';
  if (flow.total === null) return 'Zbieram pierwsze dane';
  const parts = [live ? 'Na żywo' : 'Wstrzymane', perMinute(flow.total)];
  if (flow.cache !== null) parts.push(`z cache ${percent(flow.cache)}`);
  return parts.join(', ');
}

function perMinute(n: number): string {
  return `${n} ${plural(n, 'zapytanie', 'zapytania', 'zapytań')} na minutę`;
}

interface DiagramProps {
  config: PanelConfig;
  traffic: Traffic;
  flow: Flow;
  live: boolean;
}

function Diagram({ config, traffic, flow, live }: DiagramProps) {
  const last = traffic.queries.at(-1);
  const upstream = config.upstream || traffic.state?.upstreams.join(', ') || '';
  const networks = config.subnets.map((s) => s.cidr).join(', ');
  return (
    <div className={styles.scroll}>
      <div role="img" aria-label={describe(flow, upstream)} className={styles.diagram}>
        <span className={styles.line} style={{ width: '50%', top: 59 }} />
        <span className={styles.line} style={{ width: '75%', top: 139 }} />
        <span className={styles.laneLabel} style={{ top: 34 }}>
          lokalne
        </span>
        <span className={styles.laneLabel} style={{ top: 114 }}>
          pozostałe
        </span>

        <Node at="12.5%" tall name="Klienci" meta={networks}>
          {flow.total !== null && <span>{flow.total} zap./min</span>}
          {flow.clients !== null && (
            <span title="Różne adresy źródłowe w logu z ostatniej minuty">
              {flow.clients} {plural(flow.clients, 'adres', 'adresy', 'adresów')}
            </span>
          )}
        </Node>
        <Node at="37.5%" tall accent name="CoreDNS" meta={config.deployment}>
          {flow.cache !== null && <span>z cache {percent(flow.cache)}</span>}
        </Node>
        <Node at="62.5%" top={22} name="Lokalnie" meta="strefy i cache">
          {flow.local !== null && <span>{flow.local}/min</span>}
        </Node>
        <Node at="62.5%" top={102} name="Upstream" meta={upstream || 'brak forward'}>
          {flow.upstream !== null && (
            <span title={flow.upstreamMs === null ? undefined : 'Średni czas odpowiedzi upstreamu'}>
              {flow.upstream}/min{flow.upstreamMs !== null && `, ${milliseconds(flow.upstreamMs)}`}
            </span>
          )}
        </Node>
        <Node at="87.5%" top={102} name="Internet" meta="poza siecią" />

        {last && (
          <div className={styles.last}>
            <span className={styles.lastLabel}>Ostatnie zapytanie</span>
            <span className={styles.lastName} title={`${last.name} ${last.type}`}>
              {last.name} {last.type}
            </span>
            <span className={styles.lastCode} data-color={dotColor(last)}>
              {last.rcode}, {sourceText(last)}
            </span>
          </div>
        )}
        <Dots live={live} />
      </div>
    </div>
  );
}

function describe(flow: Flow, upstream: string): string {
  if (flow.total === null) return 'Przepływ zapytań: brak danych liczbowych.';
  const parts = [`Przepływ zapytań: ${perMinute(flow.total)} od klientów do CoreDNS`];
  if (flow.local !== null) parts.push(`${flow.local} z odpowiedzią lokalną`);
  if (flow.cache !== null) parts.push(`z cache ${percent(flow.cache)}`);
  if (flow.upstream !== null) parts.push(`${flow.upstream} do upstreamu ${upstream}`.trim());
  if (flow.upstreamMs !== null) parts.push(`średni czas odpowiedzi upstreamu ${milliseconds(flow.upstreamMs)}`);
  return `${parts.join(', ')}.`;
}

interface NodeProps {
  /** Position of the center. */
  at: string;
  /** Spans both lanes. */
  tall?: boolean;
  top?: number;
  accent?: boolean;
  name: string;
  meta: string;
  children?: ReactNode;
}

function Node({ at, tall = false, top = 22, accent = false, name, meta, children }: NodeProps) {
  return (
    <div className={accent ? `${styles.node} ${styles.accent}` : styles.node} style={{ left: at, top, height: tall ? 156 : 76 }}>
      <strong>{name}</strong>
      <span className={styles.meta} title={meta}>
        {meta}
      </span>
      {children}
    </div>
  );
}

function Legend() {
  return (
    <ul className={styles.legend}>
      <li>
        <span aria-hidden="true" data-color="local" /> odpowiedź lokalna
      </li>
      <li>
        <span aria-hidden="true" data-color="local" data-hollow /> pusty krąg: z cache
      </li>
      <li>
        <span aria-hidden="true" data-color="upstream" /> przez upstream
      </li>
      <li>
        <span aria-hidden="true" data-color="nxdomain" /> NXDOMAIN
      </li>
      <li>
        <span aria-hidden="true" data-color="failure" /> SERVFAIL i inne błędy
      </li>
    </ul>
  );
}

function HintBox({ hint }: { hint: Hint }) {
  const [copied, setCopied] = useState(false);
  const { text, fragment } = hint;
  return (
    <div className={styles.hint}>
      <p>{text}</p>
      {fragment && (
        <>
          <pre>{fragment}</pre>
          <div className={styles.buttons}>
            {/* Browsers offer the clipboard only over HTTPS and on localhost. */}
            {'clipboard' in navigator && (
              <button
                type="button"
                className={styles.button}
                onClick={() => void navigator.clipboard.writeText(`${fragment}\n`).then(() => setCopied(true), () => {})}
              >
                {copied ? 'Skopiowano' : 'Kopiuj'}
              </button>
            )}
            <button type="button" className={styles.button} onClick={() => navigate('corefile')}>
              Otwórz Corefile
            </button>
          </div>
        </>
      )}
    </div>
  );
}
