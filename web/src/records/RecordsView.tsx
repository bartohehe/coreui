import { useQueryClient } from '@tanstack/react-query';
import { useEffect, useEffectEvent, useRef, useState } from 'react';
import { ApiError, zoneQuery } from '../api/client';
import type { PanelConfig, RecordType, Zone, ZoneInfo, ZoneRecord } from '../api/types';
import { PlusIcon } from '../components/icons';
import { plural } from '../lib/plural';
import { sortRows, toRecords, type Row } from '../lib/rows';
import { problemText } from '../lib/validate';
import { AddressMap } from './AddressMap';
import { RecordForm } from './RecordForm';
import { RecordTable } from './RecordTable';
import styles from './Records.module.css';
import { saveZone } from './saveZone';
import type { ZoneEdits } from './useDrafts';

interface Props {
  config: PanelConfig;
  info: ZoneInfo;
  zone: Zone;
  edits: ZoneEdits;
  /** Addresses in use across all zones and hosts files. */
  addresses: string[];
  mapOpen: boolean;
  onToggleMap: () => void;
  onToast: (text: string) => void;
  /** Opens the form for a new record, e.g. from the trace view. */
  preset?: Partial<ZoneRecord> | undefined;
  onPresetUsed?: () => void;
}

/** What the form is open for. The key gives every opening a fresh form. */
interface FormState {
  key: number;
  row: Row | null;
  preset?: Partial<ZoneRecord>;
}

const BASE_TYPES: RecordType[] = ['A', 'AAAA', 'CNAME', 'NS', 'TXT'];

/** The parent gives this component the zone name as key, so search, filter
 *  and form start fresh in every zone. */
export function RecordsView(props: Props) {
  const { config, info, zone, edits, addresses, mapOpen, onToggleMap, onToast, preset, onPresetUsed } = props;
  const client = useQueryClient();
  const { rows, saved, pending, stale } = edits;
  const editable = !config.readOnly && !zone.shared;

  const [search, setSearch] = useState('');
  const [typeFilter, setTypeFilter] = useState<RecordType | null>(null);
  const [form, setForm] = useState<FormState | null>(() =>
    preset && editable ? { key: 1, row: null, preset } : null,
  );
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');

  // The preset is used once; going back to the zone later opens no form.
  const presetUsed = useEffectEvent(() => onPresetUsed?.());
  useEffect(() => {
    presetUsed();
  }, []);

  // Keyboard focus goes back to the button that opened the form.
  const opener = useRef<Element | null>(null);
  const openForm = (row: Row | null, preset?: Partial<ZoneRecord>) => {
    opener.current = document.activeElement;
    setForm((f) => ({ key: (f?.key ?? 0) + 1, row, ...(preset && { preset }) }));
  };
  const closeForm = () => {
    setForm(null);
    if (opener.current instanceof HTMLElement) opener.current.focus();
  };

  const submit = (record: ZoneRecord) => {
    const id = form?.row?.id;
    edits.change((all) =>
      id ? all.map((r) => (r.id === id ? { ...record, id } : r)) : [...all, { ...record, id: newID() }],
    );
    closeForm();
    setError('');
  };

  const remove = (row: Row) => {
    edits.change((all) => all.filter((r) => r.id !== row.id));
    if (form?.row?.id === row.id) setForm(null);
    setError('');
  };

  const discard = () => {
    edits.discard();
    setForm(null);
    setError('');
  };

  const save = async () => {
    const records = toRecords(rows);
    setSaving(true);
    setForm(null);
    setError('');
    try {
      const result = await saveZone(client, zone, records);
      edits.discard();
      onToast(
        `Zapisano strefę ${zone.name} z numerem seryjnym ${result.serial}. ` +
          'Zmiana dotrze do poda w ciągu około minuty, a plugin file wczyta ją przy następnym sprawdzeniu.',
      );
    } catch (err) {
      setError(errorText(err, records));
    } finally {
      setSaving(false);
    }
  };

  const reload = async () => {
    await client.refetchQueries({ queryKey: zoneQuery(zone.name).queryKey });
    discard();
  };

  const query = search.trim().toLowerCase();
  const visible = sortRows(rows).filter(
    (r) =>
      (typeFilter === null || r.type === typeFilter) &&
      (!query || r.name.includes(query) || r.value.toLowerCase().includes(query)),
  );
  // MX and SRV are rare at home; their filters show up only when needed.
  const types = [...BASE_TYPES, ...(['MX', 'SRV'] as const).filter((t) => rows.some((r) => r.type === t))];

  return (
    <div className={styles.view}>
      <header className={styles.header}>
        <div>
          <h1 className={`mono ${styles.title}`}>
            {zone.name}
            <span>.</span>
          </h1>
          <p className={styles.subtitle}>
            Plik strefy <span className="mono">{info.file}</span>, numer seryjny{' '}
            <span className="mono">{zone.serial}</span>, domyślny TTL {zone.defaultTTL} s
          </p>
        </div>
        <div className={styles.buttons}>
          <button type="button" className="btn" aria-expanded={mapOpen} onClick={onToggleMap}>
            {mapOpen ? 'Ukryj mapę adresów' : 'Pokaż mapę adresów'}
          </button>
          {editable && (
            <button type="button" className="btn btn-primary" disabled={saving} onClick={() => openForm(null)}>
              <PlusIcon />
              Dodaj rekord
            </button>
          )}
        </div>
      </header>

      {zone.shared && (
        <p className="notice">Z tego pliku korzysta kilka stref, więc panel pokazuje go tylko do odczytu.</p>
      )}

      {mapOpen && (
        <AddressMap
          subnets={config.subnets}
          addresses={addresses}
          onUse={editable && !saving ? (ip) => openForm(null, { type: 'A', value: ip }) : undefined}
        />
      )}

      <div className={styles.filters}>
        <label>
          <span className="sr">Szukaj w nazwach i wartościach</span>
          <input
            className="input"
            type="search"
            placeholder="Szukaj nazwy lub wartości"
            value={search}
            onChange={(e) => setSearch(e.target.value)}
          />
        </label>
        <div role="group" aria-label="Filtruj po typie" className={styles.pills}>
          {[null, ...types].map((t) => (
            <button
              key={t ?? 'all'}
              type="button"
              className="pill"
              aria-pressed={typeFilter === t}
              onClick={() => setTypeFilter(t)}
            >
              {t ?? 'Wszystkie'}
            </button>
          ))}
        </div>
      </div>

      <div className={styles.columns}>
        <div className={styles.tableCard}>
          <RecordTable
            zone={zone.name}
            rows={visible}
            saved={saved}
            subnets={config.subnets}
            editable={editable && !saving}
            onEdit={(row) => openForm(row)}
            onRemove={remove}
          />
          {visible.length === 0 &&
            (rows.length === 0 ? (
              <div className={styles.empty}>
                <p>Ta strefa nie ma jeszcze rekordów.</p>
              </div>
            ) : (
              <div className={styles.empty}>
                <p>
                  {query ? `Żaden rekord nie pasuje do „${search.trim()}”.` : 'Ta strefa nie ma rekordów tego typu.'}
                </p>
                <button
                  type="button"
                  className="btn"
                  onClick={() => {
                    setSearch('');
                    setTypeFilter(null);
                  }}
                >
                  Wyczyść filtry
                </button>
              </div>
            ))}
          {zone.preserved.length > 0 && (
            <p className={styles.preserved}>
              W pliku {plural(zone.preserved.length, 'jest też rekord', 'są też rekordy', 'są też rekordy')}, których
              panel nie edytuje, ale zachowa przy zapisie:{' '}
              <span className="mono">{zone.preserved.map((p) => `${p.name} ${p.type}`).join(', ')}</span>
            </p>
          )}
        </div>

        {form && editable && (
          <RecordForm
            key={form.key}
            zone={zone.name}
            defaultTTL={zone.defaultTTL}
            subnets={config.subnets}
            rows={rows}
            preservedNames={zone.preserved.map((p) => p.name)}
            row={form.row}
            {...(form.preset && { preset: form.preset })}
            onSubmit={submit}
            onClose={closeForm}
          />
        )}
      </div>

      {error && !stale && (
        <p role="alert" className="error">
          {error}
        </p>
      )}

      {pending > 0 && (
        <div role="region" aria-label="Niezapisane zmiany" className={styles.pending}>
          {stale ? (
            <p role="alert">
              Strefa {zone.name} zmieniła się poza panelem. Zapis nadpisałby tamte zmiany, więc wczytaj ją od nowa i
              wprowadź swoje jeszcze raz.
            </p>
          ) : (
            <div>
              <p>
                {pending} {plural(pending, 'niezapisana zmiana', 'niezapisane zmiany', 'niezapisanych zmian')} w strefie{' '}
                {zone.name}. Zapis podniesie numer seryjny do {zone.nextSerial}.
              </p>
              {zone.losses.map((loss) => (
                <p key={loss} className={styles.loss}>
                  {LOSS_TEXT[loss]}
                </p>
              ))}
            </div>
          )}
          <div className={styles.buttons}>
            {stale ? (
              <button type="button" className="btn btn-primary" onClick={() => void reload()}>
                Wczytaj od nowa
              </button>
            ) : (
              <>
                <button type="button" className="btn btn-on-dark" disabled={saving} onClick={discard}>
                  Odrzuć zmiany
                </button>
                <button type="button" className="btn btn-primary" disabled={saving} onClick={() => void save()}>
                  {saving ? 'Zapisuję…' : 'Zapisz zmiany'}
                </button>
              </>
            )}
          </div>
        </div>
      )}
    </div>
  );
}

const LOSS_TEXT = {
  comments: 'Zapis usunie komentarze z pliku strefy.',
  generate: 'Zapis zamieni dyrektywę $GENERATE na zwykłe rekordy.',
};

const newID = () => `new-${++idCounter}`;
let idCounter = 0;

function errorText(err: unknown, records: ZoneRecord[]): string {
  if (!(err instanceof ApiError)) return 'Nie zapisano. Nieoczekiwany błąd panelu.';
  const record = err.record && records[err.record.index];
  if (err.record && record) {
    return `Nie zapisano. Rekord ${record.type} ${record.name}: ${problemText(err.record.problem, record)}`;
  }
  return `Nie zapisano. ${err.message}`;
}
