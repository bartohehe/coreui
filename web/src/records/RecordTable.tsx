import type { Subnet } from '../api/types';
import { EditIcon, TraceIcon, TrashIcon } from '../components/icons';
import { inDHCPPool } from '../lib/addressMap';
import { navigate } from '../lib/route';
import { changeOf, type Row } from '../lib/rows';
import styles from './Records.module.css';

interface Props {
  zone: string;
  rows: Row[];
  saved: Row[];
  subnets: Subnet[];
  /** False hides the buttons that change records. */
  editable: boolean;
  onEdit: (row: Row) => void;
  onRemove: (row: Row) => void;
}

export function RecordTable({ zone, rows, saved, subnets, editable, onEdit, onRemove }: Props) {
  const savedById = new Map(saved.map((r) => [r.id, r]));
  return (
    <div className="tablewrap">
      <table className={styles.table}>
        <caption className="sr">Rekordy strefy {zone}</caption>
        <thead>
          <tr>
            <th scope="col">Nazwa</th>
            <th scope="col">Typ</th>
            <th scope="col">Wartość</th>
            <th scope="col">TTL</th>
            <th scope="col">
              <span className="sr">Akcje</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((r) => {
            const change = changeOf(r, savedById);
            const fqdn = r.name === '@' ? zone : `${r.name}.${zone}`;
            const label = `rekord ${r.type} ${fqdn}`;
            return (
              <tr key={r.id}>
                <td>
                  <span className={styles.nameCell}>
                    <span className={`mono ${styles.name}`}>
                      <b>{r.name}</b>
                      {r.name !== '@' && <span>.{zone}</span>}
                    </span>
                    {change === 'new' && <span className="tag tag-new">nowy</span>}
                    {change === 'edited' && <span className="tag tag-warn">zmieniony</span>}
                  </span>
                </td>
                <td>
                  <span className={`mono ${styles.typeChip}`}>{r.type}</span>
                </td>
                <td>
                  <span className={styles.valueCell}>
                    <span className={`mono ${styles.value}`}>{r.value}</span>
                    {r.type === 'A' && inDHCPPool(r.value, subnets) && (
                      <span
                        className="tag tag-warn"
                        title="Adres leży w puli DHCP. Router może przydzielić go innemu urządzeniu."
                      >
                        DHCP
                      </span>
                    )}
                  </span>
                </td>
                <td className={styles.ttl}>{r.ttl === null ? 'domyślny' : `${r.ttl} s`}</td>
                <td className={styles.actions}>
                  <button
                    type="button"
                    className="iconbtn"
                    aria-label={`Prześledź zapytanie ${r.type} o ${fqdn}`}
                    title="Prześledź zapytanie"
                    onClick={() => navigate('trace', { name: fqdn, type: r.type })}
                  >
                    <TraceIcon />
                  </button>
                  {editable && (
                    <>
                      <button
                        type="button"
                        className="iconbtn"
                        aria-label={`Edytuj ${label}`}
                        title="Edytuj"
                        onClick={() => onEdit(r)}
                      >
                        <EditIcon />
                      </button>
                      <button
                        type="button"
                        className="iconbtn"
                        aria-label={`Usuń ${label}`}
                        title="Usuń"
                        onClick={() => onRemove(r)}
                      >
                        <TrashIcon />
                      </button>
                    </>
                  )}
                </td>
              </tr>
            );
          })}
        </tbody>
      </table>
    </div>
  );
}
