// Terminal look and zoom persist across reloads, so the rules live here instead
// of inside the 6.8k-line RemoteHostView.

export const DEFAULT_TERMINAL_FONT_SIZE = 15;
export const MIN_TERMINAL_FONT_SIZE = 9;
export const MAX_TERMINAL_FONT_SIZE = 28;

const STORAGE_KEY = 'hcp_terminal_font_size';

export const clampFontSize = (size: number) =>
  Math.min(MAX_TERMINAL_FONT_SIZE, Math.max(MIN_TERMINAL_FONT_SIZE, Math.round(size)));

type StorageLike = Pick<Storage, 'getItem' | 'setItem'>;

// Users who saved 13 or 14 were on the old default; move them to the current
// one so the terminal matches the documented size.
export const loadFontSize = (storage: StorageLike): number => {
  try {
    const saved = storage.getItem(STORAGE_KEY);
    if (saved) {
      const parsed = parseInt(saved, 10);
      if (!isNaN(parsed) && parsed >= MIN_TERMINAL_FONT_SIZE && parsed <= MAX_TERMINAL_FONT_SIZE) {
        if (parsed === 13 || parsed === 14) {
          storage.setItem(STORAGE_KEY, String(DEFAULT_TERMINAL_FONT_SIZE));
          return DEFAULT_TERMINAL_FONT_SIZE;
        }
        return parsed;
      }
    }
  } catch {
    // Private mode or a blocked storage: the default is fine.
  }
  return DEFAULT_TERMINAL_FONT_SIZE;
};

export const saveFontSize = (storage: StorageLike, size: number) => {
  try {
    storage.setItem(STORAGE_KEY, String(size));
  } catch {
    // Same as above: zoom works for this tab only.
  }
};

export const darkTerminalTheme = {
  background: '#090d16',
  foreground: '#e2e8f0',
  cursor: '#38bdf8',
  selectionBackground: '#1e293b',
  black: '#000000',
  red: '#ef4444',
  green: '#22c55e',
  yellow: '#eab308',
  blue: '#3b82f6',
  magenta: '#a855f7',
  cyan: '#06b6d4',
  white: '#ffffff',
  brightBlack: '#64748b',
  brightRed: '#f87171',
  brightGreen: '#4ade80',
  brightYellow: '#fde047',
  brightBlue: '#60a5fa',
  brightMagenta: '#c084fc',
  brightCyan: '#22d3ee',
  brightWhite: '#ffffff',
};

export const lightTerminalTheme = {
  background: '#f8fafc',
  foreground: '#1e293b',
  cursor: '#293681',
  selectionBackground: '#D0E7E6',
  black: '#0f172a',
  red: '#dc2626',
  green: '#16a34a',
  yellow: '#ca8a04',
  blue: '#2563eb',
  magenta: '#9333ea',
  cyan: '#0891b2',
  white: '#ffffff',
  brightBlack: '#94a3b8',
  brightRed: '#ef4444',
  brightGreen: '#22c55e',
  brightYellow: '#eab308',
  brightBlue: '#3b82f6',
  brightMagenta: '#a855f7',
  brightCyan: '#06b6d4',
  brightWhite: '#f1f5f9',
};
