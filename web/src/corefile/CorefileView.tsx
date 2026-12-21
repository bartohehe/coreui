import { keepPreviousData, useQuery, useQueryClient } from '@tanstack/react-query';
import { useEffect, useState } from 'react';
import { analysisQuery, ApiError, corefileQuery } from '../api/client';
import type { Corefile, PanelConfig } from '../api/types';
import { ArgoCDNotice } from '../components/ArgoCDNotice';
import { corefileProblemText } from '../lib/corefile';
import { CorefileEditor } from './CorefileEditor';
import styles from './Corefile.module.css';
import { ExecutionOrder } from './ExecutionOrder';
import { RestartDialog } from './RestartDialog';
import { saveCorefile } from './saveCorefile';
import type { CorefileEdits } from './useCorefileDraft';

interface Props {
  config: PanelConfig;
  corefile: Corefile;
  edits: CorefileEdits;
  onToast: (text: string) => void;
}

// A default export, because React.lazy needs one.
export default function CorefileView({ config, corefile, edits, onToast }: Props) {
  const client = useQueryClient();
  const [saving, setSaving] = useState(false);
  const [error, setError] = useState('');
  const [restarting, setRestarting] = useState(false);

  const { text, dirty, stale, restartNeeded } = edits;
  const check = useQuery({
    ...analysisQuery(useDebounced(text, 250)),
    enabled: dirty,
    placeholderData: keepPreviousData,
  });
  const analysis = (dirty && check.data) || corefile.analysis;

  const save = async () => {
    setSaving(true);
    setError('');
    try {
      const saved = await saveCorefile(client, corefile, text);
      edits.discard();
      // Stays set until the restart: a later save says nothing about what
      // CoreDNS runs in the meantime.
      if (saved.restartNeeded) edits.setRestartNeeded(true);
      onToast(
        saved.restartNeeded || restartNeeded
          ? 'Zapisano Corefile. Zrestartuj wdrożenie, żeby zmiany zadziałały.'
          : 'Zapisano Corefile. Zmiana dotrze do poda w ciągu około minuty, a plugin reload wczyta ją chwilę później.',
      );
    } catch (err) {
      setError(errorText(err));
    } finally {
      setSaving(false);
    }
  };

  const discard = () => {
    edits.discard();
    setError('');
  };

  const reload = async () => {
    await client.refetchQueries({ queryKey: corefileQuery.queryKey });
    discard();
  };

  return (
    <div className={styles.view}>
      <header className={styles.header}>
        <div>
          <h1>Corefile</h1>
          <p>
            ConfigMap{' '}
            <span className="mono">
              {config.namespace}/{config.configMap}
            </span>
            , klucz <span className="mono">Corefile</span>
          </p>
        </div>
        {!config.readOnly && (
          <div className={styles.buttons}>
            <button type="button" className="btn" onClick={() => setRestarting(true)}>
              Zrestartuj wdrożenie
            </button>
            {dirty && (
              <button type="button" className="btn" disabled={saving} onClick={discard}>
                Przywróć zapisany
              </button>
            )}
            <button
              type="button"
              className="btn btn-primary"
              disabled={!dirty || stale || saving}
              onClick={() => void save()}
            >
              {saving ? 'Zapisuję…' : 'Zapisz Corefile'}
            </button>
          </div>
        )}
      </header>

      <ArgoCDNotice config={config} />
      {!config.readOnly && (
        <ReloadNotice
          restartNeeded={restartNeeded}
          savedHasReload={corefile.analysis.reload}
          // A text that cannot be parsed says nothing about reload.
          editedHasReload={analysis.reload || analysis.blocks.length === 0}
        />
      )}

      {stale ? (
        <div role="alert" className={`error ${styles.stale}`}>
          <p>
            Corefile zmienił się poza panelem. Zapis nadpisałby tamte zmiany, więc wczytaj go od nowa i wprowadź swoje
            jeszcze raz.
          </p>
          <button type="button" className="btn" onClick={() => void reload()}>
            Wczytaj od nowa
          </button>
        </div>
      ) : (
        error && (
          <p role="alert" className="error">
            {error}
          </p>
        )
      )}

      <div className={styles.columns}>
        <div className={styles.editor}>
          <CorefileEditor
            value={text}
            readOnly={config.readOnly || saving}
            problems={analysis.problems}
            onChange={(next) => {
              edits.change(next);
              setError('');
            }}
          />
          <div aria-live="polite">
            {analysis.problems.map((p) => (
              <p key={`${p.code}-${p.line}-${p.detail}`} className={styles.problem}>
                {corefileProblemText(p)}
              </p>
            ))}
            {dirty && check.isError && (
              <p className={styles.problem}>Nie udało się sprawdzić zmian. {check.error.message}</p>
            )}
          </div>
        </div>
        <ExecutionOrder analysis={analysis} />
      </div>

      {restarting && (
        <RestartDialog
          config={config}
          dirty={dirty}
          onDone={() => {
            setRestarting(false);
            edits.setRestartNeeded(false);
            onToast('Kubernetes wymienia pody CoreDNS. Ile z nich jest gotowych, widać na dole menu.');
          }}
          onClose={() => setRestarting(false)}
        />
      )}
    </div>
  );
}

interface ReloadNoticeProps {
  restartNeeded: boolean;
  savedHasReload: boolean;
  editedHasReload: boolean;
}

/** Tells when CoreDNS will not load a new Corefile by itself. */
function ReloadNotice({ restartNeeded, savedHasReload, editedHasReload }: ReloadNoticeProps) {
  const plugin = <span className="mono">reload</span>;
  if (restartNeeded) {
    return <p className="notice">Zapisany Corefile czeka na restart wdrożenia. CoreDNS działa jeszcze na poprzednim.</p>;
  }
  if (!savedHasReload) {
    return (
      <p className="notice">
        W zapisanym Corefile nie ma pluginu {plugin}, więc CoreDNS nie zauważy zmian. Po zapisie zrestartuj wdrożenie.
      </p>
    );
  }
  if (!editedHasReload) {
    return (
      <p className="notice">
        W edytowanym Corefile nie ma pluginu {plugin}. Ta zmiana wczyta się jeszcze sama, ale każda następna będzie
        wymagać restartu wdrożenia.
      </p>
    );
  }
  return null;
}

function errorText(err: unknown): string {
  if (!(err instanceof ApiError)) return 'Nie zapisano. Nieoczekiwany błąd panelu.';
  return `Nie zapisano. ${err.corefile ? corefileProblemText(err.corefile) : err.message}`;
}

/** Follows a value, but only after it stopped changing for a while. */
function useDebounced(value: string, delay: number): string {
  const [settled, setSettled] = useState(value);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(value), delay);
    return () => clearTimeout(timer);
  }, [value, delay]);
  return settled;
}
