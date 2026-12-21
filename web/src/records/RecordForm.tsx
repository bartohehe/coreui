import { useEffect, useRef, useState, type FormEvent } from 'react';
import type { RecordType, Subnet, ZoneRecord } from '../api/types';
import { CloseIcon } from '../components/icons';
import { inDHCPPool } from '../lib/addressMap';
import type { Row } from '../lib/rows';
import {
  absoluteName,
  normalizeName,
  normalizeValue,
  problemText,
  RECORD_TYPES,
  validateRecord,
} from '../lib/validate';
import styles from './Records.module.css';

const PLACEHOLDERS: Record<RecordType, string> = {
  A: '192.168.1.20',
  AAAA: 'fd00::20',
  CNAME: 'router',
  TXT: '"dowolny tekst"',
  MX: '10 poczta',
  SRV: '10 5 443 router',
  NS: 'ns1',
};

const HINTS: Record<RecordType, string> = {
  A: 'Adres IPv4.',
  AAAA: 'Adres IPv6.',
  CNAME: 'Nazwa docelowa. Bez kropki na końcu jest względna wobec strefy.',
  TXT: 'Tekst w cudzysłowie.',
  MX: 'Priorytet i serwer poczty.',
  SRV: 'Priorytet, waga, port i cel.',
  NS: 'Serwer nazw dla tej nazwy.',
};

const TTLS = [
  { value: 60, label: '60 s' },
  { value: 300, label: '300 s' },
  { value: 900, label: '900 s' },
  { value: 86400, label: '1 dzień' },
];

interface Props {
  zone: string;
  defaultTTL: number;
  subnets: Subnet[];
  /** All rows of the zone, for finding conflicts. */
  rows: Row[];
  preservedNames: string[];
  /** The row being edited; null adds a new record. */
  row: Row | null;
  preset?: Partial<ZoneRecord>;
  onSubmit: (record: ZoneRecord) => void;
  onClose: () => void;
}

export function RecordForm({ zone, defaultTTL, subnets, rows, preservedNames, row, preset, onSubmit, onClose }: Props) {
  const initial = row ?? preset;
  const [name, setName] = useState(initial?.name ?? '');
  const [type, setType] = useState<RecordType>(initial?.type ?? 'A');
  const [value, setValue] = useState(initial?.value ?? '');
  const [ttl, setTTL] = useState(initial?.ttl ?? null);
  const [error, setError] = useState('');

  const nameInput = useRef<HTMLInputElement>(null);
  useEffect(() => nameInput.current?.focus(), []);

  // A TTL from the file that is not in the list must stay selectable.
  const ttls = initial?.ttl != null && !TTLS.some((t) => t.value === initial.ttl)
    ? [{ value: initial.ttl, label: `${initial.ttl} s` }, ...TTLS]
    : TTLS;

  const submit = (e: FormEvent) => {
    e.preventDefault();
    const record: ZoneRecord = { name: normalizeName(name, zone), type, value: normalizeValue(type, value, zone), ttl };
    const others = rows.filter((r) => r.id !== row?.id);
    const problem = validateRecord(zone, others, record, preservedNames);
    if (problem) setError(problemText(problem, record));
    else onSubmit(record);
  };

  const title = row ? 'Edytuj rekord' : 'Nowy rekord';
  const target = targetOf(type, normalizeValue(type, value, zone), zone);

  return (
    <form aria-label={title} onSubmit={submit} className={styles.form} noValidate>
      <div className={styles.formHead}>
        <h2>{title}</h2>
        <button type="button" className="iconbtn" aria-label="Zamknij formularz" onClick={onClose}>
          <CloseIcon />
        </button>
      </div>

      <label className="field">
        Nazwa
        <span className={styles.nameRow}>
          <input
            ref={nameInput}
            className="input mono"
            value={name}
            onChange={(e) => {
              setName(e.target.value);
              setError('');
            }}
            placeholder="np. nas"
            autoComplete="off"
            autoCapitalize="none"
            spellCheck={false}
          />
          <span className={`mono ${styles.suffix}`}>.{zone}</span>
        </span>
        <span className="hint">Wpisz @, żeby dodać rekord na wierzchołku strefy.</span>
      </label>

      <div className={styles.twoColumns}>
        <label className="field">
          Typ
          <select
            className="input"
            value={type}
            onChange={(e) => {
              setType(e.target.value as RecordType);
              setError('');
            }}
          >
            {RECORD_TYPES.map((t) => (
              <option key={t}>{t}</option>
            ))}
          </select>
        </label>
        <label className="field">
          TTL
          <select
            className="input"
            value={ttl ?? ''}
            onChange={(e) => setTTL(e.target.value === '' ? null : Number(e.target.value))}
          >
            <option value="">Domyślny ({defaultTTL} s)</option>
            {ttls.map((t) => (
              <option key={t.value} value={t.value}>
                {t.label}
              </option>
            ))}
          </select>
        </label>
      </div>

      <label className="field">
        Wartość
        <input
          className="input mono"
          value={value}
          onChange={(e) => {
            setValue(e.target.value);
            setError('');
          }}
          placeholder={PLACEHOLDERS[type]}
          autoComplete="off"
          autoCapitalize="none"
          spellCheck={false}
        />
        <span className="hint">
          {HINTS[type]}
          {target && (
            <>
              {' '}
              Wskaże na <span className="mono">{target}</span>
            </>
          )}
        </span>
      </label>

      {type === 'A' && inDHCPPool(value.trim(), subnets) && (
        <p className={styles.formWarning}>
          Ten adres leży w puli DHCP. Router może przydzielić go innemu urządzeniu.
        </p>
      )}
      {error && (
        <p role="alert" className="error">
          {error}
        </p>
      )}

      <div className={styles.buttons}>
        <button type="submit" className="btn btn-primary">
          {row ? 'Zmień rekord' : 'Dodaj rekord'}
        </button>
        <button type="button" className="btn" onClick={onClose}>
          Anuluj
        </button>
      </div>
      <p className="hint">Zmiana trafi do listy niezapisanych. CoreDNS zobaczy ją dopiero po zapisaniu strefy.</p>
    </form>
  );
}

/** The full name a value points to, shown to catch a missing final dot. */
function targetOf(type: RecordType, value: string, zone: string): string | null {
  if (type === 'A' || type === 'AAAA' || type === 'TXT') return null;
  const host = value.split(' ').at(-1);
  // Before MX and SRV are complete, the last word is still a number.
  if (!host || /^\d+$/.test(host)) return null;
  return absoluteName(host, zone);
}
