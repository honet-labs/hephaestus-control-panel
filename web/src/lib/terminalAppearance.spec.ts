import { describe, expect, it } from 'vitest';
import {
  DEFAULT_TERMINAL_FONT_SIZE,
  MAX_TERMINAL_FONT_SIZE,
  MIN_TERMINAL_FONT_SIZE,
  clampFontSize,
  loadFontSize,
  saveFontSize,
} from './terminalAppearance';

const fakeStorage = (initial: Record<string, string> = {}) => {
  const data = { ...initial };
  return {
    data,
    getItem: (k: string) => data[k] ?? null,
    setItem: (k: string, v: string) => {
      data[k] = v;
    },
  };
};

describe('clampFontSize', () => {
  it('keeps sizes inside the readable range', () => {
    expect(clampFontSize(1)).toBe(MIN_TERMINAL_FONT_SIZE);
    expect(clampFontSize(200)).toBe(MAX_TERMINAL_FONT_SIZE);
    expect(clampFontSize(16.6)).toBe(17);
  });
});

describe('loadFontSize', () => {
  it('returns the stored size', () => {
    expect(loadFontSize(fakeStorage({ hcp_terminal_font_size: '20' }))).toBe(20);
  });

  it('migrates the old defaults', () => {
    const storage = fakeStorage({ hcp_terminal_font_size: '13' });
    expect(loadFontSize(storage)).toBe(DEFAULT_TERMINAL_FONT_SIZE);
    expect(storage.data.hcp_terminal_font_size).toBe(String(DEFAULT_TERMINAL_FONT_SIZE));
  });

  it('rejects garbage and out-of-range values', () => {
    expect(loadFontSize(fakeStorage({ hcp_terminal_font_size: 'huge' }))).toBe(DEFAULT_TERMINAL_FONT_SIZE);
    expect(loadFontSize(fakeStorage({ hcp_terminal_font_size: '4' }))).toBe(DEFAULT_TERMINAL_FONT_SIZE);
    expect(loadFontSize(fakeStorage())).toBe(DEFAULT_TERMINAL_FONT_SIZE);
  });

  it('survives blocked storage', () => {
    const blocked = {
      getItem: () => {
        throw new Error('denied');
      },
      setItem: () => {
        throw new Error('denied');
      },
    };
    expect(loadFontSize(blocked)).toBe(DEFAULT_TERMINAL_FONT_SIZE);
    expect(() => saveFontSize(blocked, 18)).not.toThrow();
  });
});

describe('saveFontSize', () => {
  it('writes the size it is given', () => {
    const storage = fakeStorage();
    saveFontSize(storage, 19);
    expect(storage.data.hcp_terminal_font_size).toBe('19');
  });
});
