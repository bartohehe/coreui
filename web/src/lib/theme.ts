import { useState } from 'react';

export type Theme = 'dark' | 'light';

const KEY = 'coreui.theme';

/** The saved theme; dark when nothing is saved. */
export function savedTheme(): Theme {
  try {
    return localStorage.getItem(KEY) === 'light' ? 'light' : 'dark';
  } catch {
    return 'dark'; // storage can be blocked by browser settings
  }
}

export function applyTheme(theme: Theme): void {
  const root = document.documentElement;
  root.classList.toggle('theme-light', theme === 'light');
  root.classList.toggle('theme-dark', theme === 'dark');
  document
    .querySelector('meta[name="theme-color"]')
    ?.setAttribute('content', getComputedStyle(root).getPropertyValue('--ground').trim());
}

export function useTheme(): [Theme, () => void] {
  const [theme, setTheme] = useState(savedTheme);
  const toggle = () => {
    const next = theme === 'dark' ? 'light' : 'dark';
    applyTheme(next);
    setTheme(next);
    try {
      localStorage.setItem(KEY, next);
    } catch {
      // Without storage the choice lasts until reload.
    }
  };
  return [theme, toggle];
}
