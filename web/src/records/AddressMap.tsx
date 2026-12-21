import type { Subnet } from '../api/types';
import { buildRow, shortIP, type Span } from '../lib/addressMap';
import { plural } from '../lib/plural';
import styles from './AddressMap.module.css';

interface Props {
  subnets: Subnet[];
  /** Every address from A records of all zones and from the hosts files. */
  addresses: string[];
  /** Undefined hides the "Użyj" buttons. */
  onUse?: ((ip: string) => void) | undefined;
}

export function AddressMap({ subnets, addresses, onUse }: Props) {
  return (
    <section aria-labelledby="map-h" className={styles.card}>
      <div className={styles.head}>
        <h2 id="map-h">Adresy w sieci</h2>
        <ul className={styles.legend}>
          <li>
            <span aria-hidden="true" className={styles.usedSwatch} />
            rekord A lub wpis w hosts
          </li>
          <li>
            <span aria-hidden="true" className={styles.reservedSwatch} />
            zarezerwowane
          </li>
          <li>
            <span aria-hidden="true" className={styles.dhcpSwatch} />
            pula DHCP
          </li>
        </ul>
      </div>

      {subnets.length === 0 && (
        <p className={styles.empty}>
          Brak podsieci w konfiguracji. Dodaj sekcję <span className="mono">subnets</span> do{' '}
          <span className="mono">config.yaml</span>, wzór jest w <span className="mono">config.example.yaml</span>.
        </p>
      )}

      {subnets.map((subnet) => {
        const row = buildRow(subnet, addresses);
        const next = row.next;
        return (
          <div key={subnet.cidr} className={styles.row}>
            <div className={styles.label}>
              <strong>{row.name}</strong>
              <span className="mono">{row.cidr}</span>
            </div>
            <div aria-hidden="true" className={styles.bar}>
              {row.dhcp && <span className={styles.dhcp} style={place(row.dhcp)} />}
              {row.used.map((s) => (
                <span key={s.left} className={styles.used} style={place(s)} />
              ))}
              {row.reserved.map((s) => (
                <span key={s.left} className={styles.reserved} style={place(s)} />
              ))}
            </div>
            <div className={styles.side}>
              <span>
                {row.usedCount} {plural(row.usedCount, 'zajęty', 'zajęte', 'zajętych')}
              </span>
              {next && onUse && (
                <button
                  type="button"
                  className="pill mono"
                  aria-label={`Dodaj rekord A z adresem ${next}`}
                  onClick={() => onUse(next)}
                >
                  Użyj {shortIP(next, row.cidr)}
                </button>
              )}
            </div>
            <Details subnet={subnet} />
          </div>
        );
      })}
    </section>
  );
}

const place = (s: Span) => ({ left: `${s.left}%`, width: `${s.width}%` });

/** Says in words what the colors on the bar stand for. */
function Details({ subnet }: { subnet: Subnet }) {
  const range = (from: string, to: string) =>
    from === to ? shortIP(from, subnet.cidr) : `${shortIP(from, subnet.cidr)}–${shortIP(to, subnet.cidr)}`;
  const parts = subnet.reserved.map((r) => ({ range: range(r.from, r.to), label: r.label }));
  if (subnet.dhcp) parts.push({ range: range(subnet.dhcp.from, subnet.dhcp.to), label: 'pula DHCP' });
  if (parts.length === 0) return null;
  return (
    <ul className={styles.details}>
      {parts.map((p) => (
        <li key={p.range}>
          <span className="mono">{p.range}</span> {p.label}
        </li>
      ))}
    </ul>
  );
}
