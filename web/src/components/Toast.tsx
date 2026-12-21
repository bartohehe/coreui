import { useCallback, useEffect, useState } from 'react';
import styles from './Toast.module.css';

const VISIBLE_MS = 8000;

/**
 * Returns a function that shows a short message, and the message element.
 * hidden is for when something else occupies the bottom of the page.
 */
export function useToast(hidden: boolean) {
  // An object, so that the same text shown twice restarts the timer.
  const [toast, setToast] = useState<{ text: string } | null>(null);

  useEffect(() => {
    if (!toast) return;
    const timer = setTimeout(() => setToast(null), VISIBLE_MS);
    return () => clearTimeout(timer);
  }, [toast]);

  const show = useCallback((text: string) => setToast({ text }), []);
  // The live region is always present: screen readers announce only changes
  // inside a region that already exists.
  const element = (
    <div aria-live="polite" className={styles.region}>
      {toast && !hidden && <div className={styles.toast}>{toast.text}</div>}
    </div>
  );
  return [show, element] as const;
}
