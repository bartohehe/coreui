import { useMutation, useQueryClient } from '@tanstack/react-query';
import { useEffect, useRef } from 'react';
import { restartDeployment } from '../api/client';
import type { PanelConfig } from '../api/types';
import styles from './Corefile.module.css';

interface Props {
  config: PanelConfig;
  /** The editor has changes the restart will not include. */
  dirty: boolean;
  onDone: () => void;
  onClose: () => void;
}

/** Asks before restarting. It is mounted only while it is open. */
export function RestartDialog({ config, dirty, onDone, onClose }: Props) {
  const client = useQueryClient();
  const restart = useMutation({
    mutationFn: restartDeployment,
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ['status'] });
      onDone();
    },
  });

  // showModal, unlike the open attribute, keeps the focus inside the dialog
  // and closes it with Escape.
  const dialog = useRef<HTMLDialogElement>(null);
  useEffect(() => dialog.current?.showModal(), []);

  return (
    <dialog ref={dialog} aria-labelledby="restart-h" className={styles.dialog} onClose={onClose}>
      <h2 id="restart-h">Zrestartować wdrożenie?</h2>
      <p>
        Kubernetes wymieni pody wdrożenia{' '}
        <span className="mono">
          {config.namespace}/{config.deployment}
        </span>{' '}
        na nowe, które wczytają zapisany Corefile. W czasie wymiany DNS może przez chwilę nie odpowiadać.
      </p>
      {dirty && <p className="notice">Masz niezapisane zmiany w Corefile. Restart ich nie obejmie.</p>}
      {restart.isError && (
        <p role="alert" className="error">
          Nie zrestartowano. {restart.error.message}
        </p>
      )}
      <div className={styles.buttons}>
        <button type="button" className="btn btn-primary" disabled={restart.isPending} onClick={() => restart.mutate()}>
          {restart.isPending ? 'Restartuję…' : 'Zrestartuj'}
        </button>
        <button type="button" className="btn" onClick={() => dialog.current?.close()}>
          Anuluj
        </button>
      </div>
    </dialog>
  );
}
